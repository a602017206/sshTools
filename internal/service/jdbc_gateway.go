package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/service/jdbcproto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const jdbcAgentClientUnavailableMessage = "AGENT_UNAVAILABLE: JDBC agent client not configured"

type JdbcAgentClient interface {
	OpenSession(ctx context.Context, request *jdbcproto.OpenSessionRequest) (*jdbcproto.OpenSessionResponse, error)
	ExecuteQuery(ctx context.Context, request *jdbcproto.ExecuteQueryRequest) (*jdbcproto.QueryResult, error)
	ListSchemas(ctx context.Context, request *jdbcproto.ListSchemasRequest) (*jdbcproto.ListSchemasResponse, error)
	ListRoutines(ctx context.Context, request *jdbcproto.ListRoutinesRequest) (*jdbcproto.ListRoutinesResponse, error)
	ListTables(ctx context.Context, request *jdbcproto.ListTablesRequest) (*jdbcproto.ListTablesResponse, error)
	ListColumns(ctx context.Context, request *jdbcproto.ListColumnsRequest) (*jdbcproto.ListColumnsResponse, error)
	CloseSession(ctx context.Context, request *jdbcproto.CloseSessionRequest) (*jdbcproto.CloseSessionResponse, error)
}

type JdbcGatewayService struct {
	client          JdbcAgentClient
	token           string
	profileResolver func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error)
}

func NewJdbcGatewayService(client JdbcAgentClient, token string) *JdbcGatewayService {
	return &JdbcGatewayService{client: client, token: token}
}

func (s *JdbcGatewayService) SetProfileResolver(resolver func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error)) {
	s.profileResolver = resolver
}

func (s *JdbcGatewayService) ConnectDatabase(ctx context.Context, sessionID string, cfg config.DatabaseConfig) error {
	if s.client == nil {
		return MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	if s.profileResolver == nil {
		return MapJDBCAgentError("DRIVER_MISSING: JDBC driver profile resolver not configured")
	}
	profile, err := s.profileResolver(ctx, cfg)
	if err != nil {
		return mapJdbcGatewayError(err)
	}
	profile, properties := jdbcConnectionProfile(profile, cfg)
	request := &jdbcproto.OpenSessionRequest{
		Token:     s.token,
		SessionId: sessionID,
		Profile: &jdbcproto.DriverProfile{
			Id:          profile.ID,
			DriverClass: profile.DriverClass,
			UrlTemplate: profile.URLTemplate,
			JarPaths:    profileJarPaths(profile),
		},
		Host:       cfg.Host,
		Port:       int32(cfg.Port),
		Database:   cfg.Database,
		User:       cfg.User,
		Password:   cfg.Password,
		Properties: properties,
	}
	if _, err := s.client.OpenSession(ctx, request); err != nil {
		return mapJdbcGatewayError(err)
	}
	return nil
}

func jdbcConnectionProfile(profile config.JDBCDriverProfile, cfg config.DatabaseConfig) (config.JDBCDriverProfile, map[string]string) {
	properties := make(map[string]string, len(cfg.Properties))
	for key, value := range cfg.Properties {
		if key != "oracleConnectionMode" {
			properties[key] = value
		}
	}
	if strings.EqualFold(cfg.DBType, "oracle") && strings.EqualFold(cfg.Properties["oracleConnectionMode"], "sid") {
		profile.URLTemplate = "jdbc:oracle:thin:@{host}:{port}:{database}"
	}
	return profile, properties
}

func (s *JdbcGatewayService) ExecuteQuery(ctx context.Context, sessionID string, query string) (*QueryResult, error) {
	if s.client == nil {
		return nil, MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	result, err := s.client.ExecuteQuery(ctx, &jdbcproto.ExecuteQueryRequest{
		Token:     s.token,
		SessionId: sessionID,
		Sql:       sanitizeJDBCSQL(query),
	})
	if err != nil {
		return nil, mapJdbcGatewayError(err)
	}
	rows := make([][]interface{}, 0, len(result.GetRows()))
	for _, row := range result.GetRows() {
		values := make([]interface{}, 0, len(row.GetValues()))
		for _, value := range row.GetValues() {
			values = append(values, value)
		}
		for _, index := range row.GetNullIndices() {
			if uint64(index) < uint64(len(values)) {
				values[index] = nil
			}
		}
		rows = append(rows, values)
	}
	return &QueryResult{
		Columns:  result.GetColumns(),
		Rows:     rows,
		Affected: int(result.GetAffected()),
	}, nil
}

func (s *JdbcGatewayService) ListTables(ctx context.Context, sessionID, database string) ([]string, error) {
	return s.ListTablesInSchema(ctx, sessionID, database, "")
}

// ListTablesInSchema returns tables visible under a catalog and schema.
func (s *JdbcGatewayService) ListTablesInSchema(ctx context.Context, sessionID, database, schema string) ([]string, error) {
	return s.ListObjects(ctx, sessionID, database, schema, nil)
}

// ListObjects returns JDBC metadata objects restricted to the requested types.
func (s *JdbcGatewayService) ListObjects(ctx context.Context, sessionID, database, schema string, types []string) ([]string, error) {
	if s.client == nil {
		return nil, MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	result, err := s.client.ListTables(ctx, &jdbcproto.ListTablesRequest{
		Token:     s.token,
		SessionId: sessionID,
		Catalog:   database,
		Schema:    schema,
		Types:     types,
	})
	if err != nil {
		return nil, mapJdbcGatewayError(err)
	}
	return result.GetTables(), nil
}

// ListSchemas returns schemas reported by the active JDBC driver.
func (s *JdbcGatewayService) ListSchemas(ctx context.Context, sessionID, database string) ([]string, error) {
	if s.client == nil {
		return nil, MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	result, err := s.client.ListSchemas(ctx, &jdbcproto.ListSchemasRequest{Token: s.token, SessionId: sessionID, Catalog: database})
	if err != nil {
		return nil, mapJdbcGatewayError(err)
	}
	return result.GetSchemas(), nil
}

func (s *JdbcGatewayService) ListRoutines(ctx context.Context, sessionID, database, schema string, functions bool) ([]string, error) {
	if s.client == nil {
		return nil, MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	result, err := s.client.ListRoutines(ctx, &jdbcproto.ListRoutinesRequest{Token: s.token, SessionId: sessionID, Catalog: database, Schema: schema, Functions: functions})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return []string{}, nil
		}
		return nil, mapJdbcGatewayError(err)
	}
	return result.GetRoutines(), nil
}

func (s *JdbcGatewayService) ListDatabases(context.Context, string) ([]string, error) {
	return nil, fmt.Errorf("JDBC agent 暂未实现数据库列表")
}

func (s *JdbcGatewayService) GetTableSchema(ctx context.Context, sessionID, table string) (*config.TableSchema, error) {
	return s.GetTableSchemaInDatabaseAndSchema(ctx, sessionID, "", "", table)
}

// GetTableSchemaInSchema loads table metadata scoped to a database schema.
func (s *JdbcGatewayService) GetTableSchemaInSchema(ctx context.Context, sessionID, schema, table string) (*config.TableSchema, error) {
	return s.GetTableSchemaInDatabaseAndSchema(ctx, sessionID, "", schema, table)
}

// GetTableSchemaInDatabaseAndSchema loads table metadata scoped to a JDBC catalog and schema.
func (s *JdbcGatewayService) GetTableSchemaInDatabaseAndSchema(ctx context.Context, sessionID, database, schema, table string) (*config.TableSchema, error) {
	if s.client == nil {
		return nil, MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	result, err := s.client.ListColumns(ctx, &jdbcproto.ListColumnsRequest{
		Token:     s.token,
		SessionId: sessionID,
		Catalog:   database,
		Schema:    schema,
		Table:     table,
	})
	if err != nil {
		return nil, mapJdbcGatewayError(err)
	}
	columns := make([]config.ColumnSchema, 0, len(result.GetColumns()))
	for _, column := range result.GetColumns() {
		columns = append(columns, config.ColumnSchema{
			Name:          column.GetName(),
			Type:          column.GetType(),
			Nullable:      column.GetNullable(),
			IsPrimaryKey:  column.GetPrimaryKey(),
			ColumnSize:    int(column.GetColumnSize()),
			DecimalDigits: int(column.GetDecimalDigits()),
			DefaultValue:  column.GetDefaultValue(),
			HasDefault:    column.GetHasDefault(),
			Description:   column.GetDescription(),
		})
	}
	return &config.TableSchema{TableName: table, Columns: columns}, nil
}

func (s *JdbcGatewayService) CloseDatabase(ctx context.Context, sessionID string) error {
	if s.client == nil {
		return MapJDBCAgentError(jdbcAgentClientUnavailableMessage)
	}
	_, err := s.client.CloseSession(ctx, &jdbcproto.CloseSessionRequest{
		Token:     s.token,
		SessionId: sessionID,
	})
	if err != nil {
		return mapJdbcGatewayError(err)
	}
	return nil
}

func profileJarPaths(profile config.JDBCDriverProfile) []string {
	paths := make([]string, 0, len(profile.Jars))
	for _, jar := range profile.Jars {
		if filepath.IsAbs(jar.Name) {
			paths = append(paths, jar.Name)
			continue
		}
		paths = append(paths, filepath.Join(profile.InstallPath, "jars", jar.Name))
	}
	return paths
}

func mapJdbcGatewayError(err error) error {
	if err == nil {
		return nil
	}
	var jdbcErr *JDBCError
	if errors.As(err, &jdbcErr) {
		return err
	}
	return newJDBCError(err.Error(), err)
}

// sanitizeJDBCSQL strips trailing statement terminators. Oracle JDBC rejects a
// trailing semicolon with ORA-00933 ("SQL command not properly ended").
func sanitizeJDBCSQL(query string) string {
	trimmed := strings.TrimSpace(query)
	for strings.HasSuffix(trimmed, ";") {
		trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, ";"))
	}
	return trimmed
}

var (
	oracleSQLPlusSlash      = regexp.MustCompile(`(?m)\s*/\s*$`)
	oracleConstraintEnable  = regexp.MustCompile(`(?i)(\b(?:NOT\s+NULL|NULL|UNIQUE|(?:PRIMARY|FOREIGN)\s+KEY\s*\([^)]*\)))\s+(ENABLE|DISABLE)\b`)
	oracleEnableBeforeClose = regexp.MustCompile(`(?i)\s+(ENABLE|DISABLE)\s*\)`)
	oraclePhysicalTail      = regexp.MustCompile(`(?is)\)\s*(SEGMENT\s+CREATION|PCTFREE|PCTUSED|INITRANS|MAXTRANS|NOCOMPRESS|COMPRESS|LOGGING|NOLOGGING|TABLESPACE|STORAGE)\b.*\z`)
)

// sanitizeOracleExecutableSQL makes DBMS_METADATA / Navicat style CREATE TABLE
// runnable over JDBC. Oracle rejects column-level ENABLE (ORA-00922) and
// SQL*Plus "/" terminators; physical storage clauses are also dropped so the
// statement does not depend on a specific tablespace.
func sanitizeOracleExecutableSQL(query string) string {
	sql := oracleSQLPlusSlash.ReplaceAllString(sanitizeJDBCSQL(query), "")
	sql = oracleConstraintEnable.ReplaceAllString(sql, "$1")
	sql = oracleEnableBeforeClose.ReplaceAllString(sql, ")")
	sql = oraclePhysicalTail.ReplaceAllString(sql, ")")
	return strings.TrimSpace(sql)
}
