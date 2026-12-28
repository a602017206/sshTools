package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"AHaSSHTools/internal/config"
)

type JDBCAgentConnectionProvider interface {
	Client(ctx context.Context) (*JDBCAgentConnection, error)
	Restart(ctx context.Context) (*JDBCAgentConnection, error)
}

type ManagedJDBCGateway struct {
	supervisor      JDBCAgentConnectionProvider
	profileResolver func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error)

	mu       sync.RWMutex
	sessions map[string]config.DatabaseConfig
}

func NewManagedJDBCGateway(supervisor JDBCAgentConnectionProvider) *ManagedJDBCGateway {
	return &ManagedJDBCGateway{
		supervisor: supervisor,
		sessions:   make(map[string]config.DatabaseConfig),
	}
}

func (s *ManagedJDBCGateway) SetProfileResolver(resolver func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error)) {
	s.profileResolver = resolver
}

func (s *ManagedJDBCGateway) ConnectDatabase(ctx context.Context, sessionID string, cfg config.DatabaseConfig) error {
	gateway, err := s.gateway(ctx, false)
	if err != nil {
		return err
	}
	err = gateway.ConnectDatabase(ctx, sessionID, cfg)
	if isJDBCAgentUnavailable(err) {
		gateway, restartErr := s.gateway(ctx, true)
		if restartErr != nil {
			return restartErr
		}
		err = gateway.ConnectDatabase(ctx, sessionID, cfg)
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.sessions[sessionID] = cfg
	s.mu.Unlock()
	return nil
}

func (s *ManagedJDBCGateway) ExecuteQuery(ctx context.Context, sessionID, query string) (*QueryResult, error) {
	cfg, _ := s.sessionConfig(sessionID)
	if strings.EqualFold(cfg.DBType, "oracle") {
		query = sanitizeOracleExecutableSQL(query)
	}
	result, err := managedGatewayCall(s, ctx, sessionID, func(gateway *JdbcGatewayService) (*QueryResult, error) {
		return gateway.ExecuteQuery(ctx, sessionID, query)
	})
	if err != nil && strings.EqualFold(cfg.DBType, "opengauss") {
		// 保留服务端诊断，不能自动移除条件或重新执行 DDL。
		message := strings.ToUpper(err.Error())
		if strings.Contains(message, "NOT EXISTS") && (strings.Contains(message, "SYNTAX ERROR") || strings.Contains(message, "语法错误")) &&
			strings.Contains(strings.ToUpper(strings.Join(strings.Fields(query), " ")), "ADD COLUMN IF NOT EXISTS") {
			return nil, fmt.Errorf("%w。当前 openGauss 可能不支持 ADD COLUMN IF NOT EXISTS，请先确认目标表没有该字段，再使用 ADD COLUMN", err)
		}
	}
	return result, err
}

func (s *ManagedJDBCGateway) ListTables(ctx context.Context, sessionID, database string) ([]string, error) {
	return s.ListObjects(ctx, sessionID, database, "", nil)
}

func (s *ManagedJDBCGateway) ListTablesInSchema(ctx context.Context, sessionID, database, schema string) ([]string, error) {
	return s.ListObjects(ctx, sessionID, database, schema, nil)
}

func (s *ManagedJDBCGateway) ListObjects(ctx context.Context, sessionID, database, schema string, types []string) ([]string, error) {
	return metadataCall(s, ctx, sessionID, database, func(gateway *JdbcGatewayService, id string) ([]string, error) {
		catalog, scopedSchema := s.objectScope(sessionID, database, schema)
		if cfg, ok := s.sessionConfig(sessionID); ok && (cfg.DBType == "duckdb" || cfg.DBType == "h2") && len(types) == 0 {
			types = []string{"TABLE", "BASE TABLE"}
		}
		return gateway.ListObjects(ctx, id, catalog, scopedSchema, types)
	})
}

func (s *ManagedJDBCGateway) ListSchemas(ctx context.Context, sessionID, database string) ([]string, error) {
	return metadataCall(s, ctx, sessionID, database, func(gateway *JdbcGatewayService, id string) ([]string, error) {
		return gateway.ListSchemas(ctx, id, s.jdbcCatalog(sessionID, database))
	})
}

func (s *ManagedJDBCGateway) ListRoutines(ctx context.Context, sessionID, database, schema string, functions bool) ([]string, error) {
	return metadataCall(s, ctx, sessionID, database, func(gateway *JdbcGatewayService, id string) ([]string, error) {
		return gateway.ListRoutines(ctx, id, s.jdbcCatalog(sessionID, database), schema, functions)
	})
}

func (s *ManagedJDBCGateway) ListDatabases(ctx context.Context, sessionID string) ([]string, error) {
	cfg, ok := s.sessionConfig(sessionID)
	if !ok {
		return nil, fmt.Errorf("JDBC session 不存在: %s", sessionID)
	}

	var query string
	switch cfg.DBType {
	case "mysql", "mariadb", "percona", "tidb", "oceanbase", "doris", "starrocks", "clickhouse":
		query = "SHOW DATABASES"
	case "h2":
		query = "SELECT CURRENT_CATALOG"
	case "sqlite":
		return []string{"main"}, nil
	case "duckdb", "cockroachdb", "yugabytedb":
		query = "SELECT current_database()"
	case "postgresql", "kingbase", "opengauss", "timescaledb", "greenplum":
		query = "SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname"
	default:
		return nil, fmt.Errorf("数据库类型 %s 暂不支持列出数据库", cfg.DBType)
	}

	result, err := s.ExecuteQuery(ctx, sessionID, query)
	if err != nil {
		return nil, err
	}
	databases := make([]string, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) > 0 {
			databases = append(databases, fmt.Sprint(row[0]))
		}
	}
	return databases, nil
}

func (s *ManagedJDBCGateway) GetTableSchema(ctx context.Context, sessionID, table string) (*config.TableSchema, error) {
	return s.GetTableSchemaInDatabaseAndSchema(ctx, sessionID, "", "", table)
}

// GetTableSchemaInSchema delegates schema-scoped metadata loading to the active JDBC agent.
func (s *ManagedJDBCGateway) GetTableSchemaInSchema(ctx context.Context, sessionID, schema, table string) (*config.TableSchema, error) {
	return s.GetTableSchemaInDatabaseAndSchema(ctx, sessionID, "", schema, table)
}

// GetTableSchemaInDatabaseAndSchema delegates catalog and schema scoped metadata loading to the active JDBC agent.
func (s *ManagedJDBCGateway) GetTableSchemaInDatabaseAndSchema(ctx context.Context, sessionID, database, schema, table string) (*config.TableSchema, error) {
	return metadataCall(s, ctx, sessionID, database, func(gateway *JdbcGatewayService, id string) (*config.TableSchema, error) {
		catalog, scopedSchema := s.objectScope(sessionID, database, schema)
		return gateway.GetTableSchemaInDatabaseAndSchema(ctx, id, catalog, scopedSchema, table)
	})
}

// PostgreSQL 系列只能从连接当前库读取元数据。即使请求已取消，也要释放短连接。
func metadataCall[T any](s *ManagedJDBCGateway, ctx context.Context, sessionID, database string, read func(*JdbcGatewayService, string) (T, error)) (T, error) {
	return managedGatewayCall(s, ctx, sessionID, func(gateway *JdbcGatewayService) (T, error) {
		cfg, temporary := s.postgreSQLMetadataSession(sessionID, database)
		if !temporary {
			return read(gateway, sessionID)
		}
		id := fmt.Sprintf("%s-metadata-%d", sessionID, time.Now().UnixNano())
		cfg.QuerySchema, cfg.QueryDatabase = "", ""
		if err := gateway.ConnectDatabase(ctx, id, cfg); err != nil {
			var zero T
			return zero, err
		}
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = gateway.CloseDatabase(closeCtx, id)
		}()
		return read(gateway, id)
	})
}

func (s *ManagedJDBCGateway) CloseDatabase(ctx context.Context, sessionID string) error {
	gateway, err := s.gateway(ctx, false)
	if err == nil {
		err = gateway.CloseDatabase(ctx, sessionID)
	}
	s.mu.Lock()
	delete(s.sessions, sessionID)
	s.mu.Unlock()
	return err
}

// ActiveSessionConfigs returns a snapshot of JDBC session configurations.
func (s *ManagedJDBCGateway) ActiveSessionConfigs() map[string]config.DatabaseConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sessions := make(map[string]config.DatabaseConfig, len(s.sessions))
	for sessionID, cfg := range s.sessions {
		sessions[sessionID] = cfg
	}
	return sessions
}

func (s *ManagedJDBCGateway) objectScope(sessionID, database, schema string) (string, string) {
	cfg, _ := s.sessionConfig(sessionID)
	switch cfg.DBType {
	case "clickhouse":
		return "", database
	case "h2":
		if schema == "" {
			schema = "PUBLIC"
		}
		return "", schema
	case "duckdb":
		if schema == "" {
			schema = "main"
		}
		return "", schema
	case "sqlite":
		return "", ""
	case "cockroachdb", "yugabytedb":
		if schema == "" {
			schema = "public"
		}
		return "", schema
	}
	return s.jdbcCatalog(sessionID, database), schema
}

func (s *ManagedJDBCGateway) jdbcCatalog(sessionID, database string) string {
	cfg, ok := s.sessionConfig(sessionID)
	if !ok {
		return database
	}
	switch strings.ToLower(cfg.DBType) {
	case "oracle", "dm", "h2":
		// Oracle/达梦的服务名不是 JDBC catalog；传入会导致元数据扫描异常缓慢。
		return ""
	case "postgresql", "kingbase", "opengauss", "timescaledb", "greenplum", "cockroachdb", "yugabytedb":
		// PostgreSQL 兼容数据库在一个连接内按 schema 暴露对象。数据库名并非
		// 可用于 getTables 的 catalog，传入后会把结果错误过滤为空。
		return ""
	default:
		return database
	}
}

// postgreSQLMetadataSession opens a short-lived connection when a PostgreSQL
// browser node targets another database. PostgreSQL has no cross-database
// metadata catalog, so the primary connection cannot list that node's tables.
func (s *ManagedJDBCGateway) postgreSQLMetadataSession(sessionID, database string) (config.DatabaseConfig, bool) {
	cfg, ok := s.sessionConfig(sessionID)
	if !ok {
		return config.DatabaseConfig{}, false
	}
	if usesPostgresDatabaseSession(cfg.DBType) {
		requestedDatabase := strings.TrimSpace(database)
		if requestedDatabase != "" && requestedDatabase != cfg.Database {
			cfg.Database = requestedDatabase
			return cfg, true
		}
	}
	return config.DatabaseConfig{}, false
}

func managedGatewayCall[T any](s *ManagedJDBCGateway, ctx context.Context, sessionID string, call func(*JdbcGatewayService) (T, error)) (T, error) {
	var zero T
	gateway, err := s.gateway(ctx, false)
	if err != nil {
		return zero, err
	}
	result, err := call(gateway)
	if err == nil {
		return result, nil
	}

	cfg, ok := s.sessionConfig(sessionID)
	if !ok {
		return result, err
	}

	afterReconnect := func(reconnected *JdbcGatewayService) (T, error) {
		// 新连接能恢复库名，但无法恢复 MySQL 用户变量和事务。
		if cfg.QueryDatabase != "" {
			return zero, &JDBCError{
				Code:    JDBCErrorConnectionLost,
				Message: "MySQL 已重连，会话变量和事务状态已丢失。当前语句未自动重试，请核对执行结果后重新初始化会话。",
				Err:     err,
			}
		}
		return call(reconnected)
	}
	if isJDBCAgentUnavailable(err) {
		recoveredGateway, restartErr := s.gateway(ctx, true)
		if restartErr != nil {
			return zero, restartErr
		}
		if reopenErr := recoveredGateway.ConnectDatabase(ctx, sessionID, cfg); reopenErr != nil {
			return zero, fmt.Errorf("恢复 JDBC session 失败: %w", reopenErr)
		}
		return afterReconnect(recoveredGateway)
	}

	if isJDBCSessionStale(err) {
		_ = gateway.CloseDatabase(ctx, sessionID)
		if reopenErr := gateway.ConnectDatabase(ctx, sessionID, cfg); reopenErr != nil {
			return zero, &JDBCError{
				Code:    JDBCErrorConnectionLost,
				Message: fmt.Sprintf("数据库连接已断开，自动重连失败: %v", reopenErr),
				Err:     reopenErr,
			}
		}
		return afterReconnect(gateway)
	}

	return result, err
}

func (s *ManagedJDBCGateway) gateway(ctx context.Context, restart bool) (*JdbcGatewayService, error) {
	if s.supervisor == nil {
		return nil, &JDBCError{Code: JDBCErrorAgentUnavailable, Message: "JDBC agent supervisor 未配置"}
	}
	var (
		connection *JDBCAgentConnection
		err        error
	)
	if restart {
		connection, err = s.supervisor.Restart(ctx)
	} else {
		connection, err = s.supervisor.Client(ctx)
	}
	if err != nil {
		return nil, err
	}
	if connection == nil || connection.Client == nil {
		return nil, &JDBCError{Code: JDBCErrorAgentUnavailable, Message: "JDBC agent client 不可用"}
	}
	gateway := NewJdbcGatewayService(connection.Client, connection.Token)
	gateway.SetProfileResolver(s.profileResolver)
	return gateway, nil
}

func (s *ManagedJDBCGateway) sessionConfig(sessionID string) (config.DatabaseConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok := s.sessions[sessionID]
	return cfg, ok
}

func isJDBCAgentUnavailable(err error) bool {
	var jdbcErr *JDBCError
	return errors.As(err, &jdbcErr) && jdbcErr.Code == JDBCErrorAgentUnavailable
}
