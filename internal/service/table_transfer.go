package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/service/jdbcproto"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const MaxTransferRows = 5000
const MaxTableFileBytes = 8 << 20

type TableChangeSet struct {
	Database string           `json:"database"`
	Schema   string           `json:"schema"`
	Table    string           `json:"table"`
	Product  string           `json:"product"`
	Columns  []string         `json:"columns"`
	Keys     []string         `json:"keys"`
	Rows     []TransferChange `json:"rows"`
}

type TransferChange struct {
	Number uint32    `json:"number"`
	Values []*string `json:"values"`
	Before []*string `json:"before,omitempty"`
}

type tableWriterClient interface {
	ApplyTableChanges(context.Context, *jdbcproto.ApplyTableChangesRequest) (*jdbcproto.QueryResult, error)
}

func (c grpcJdbcAgentClient) ApplyTableChanges(ctx context.Context, r *jdbcproto.ApplyTableChangesRequest) (*jdbcproto.QueryResult, error) {
	return c.client.ApplyTableChanges(ctx, r)
}

// ApplyTableRows 只写入已确认的变更。连接失效时不能用普通查询的自动重试路径。
func (s *ManagedJDBCGateway) ApplyTableRows(sessionID, payload string) (int, error) {
	var changes TableChangeSet
	if len(payload) > 2*MaxTableFileBytes {
		return 0, fmt.Errorf("数据过大，请分批提交")
	}
	if err := json.Unmarshal([]byte(payload), &changes); err != nil {
		return 0, fmt.Errorf("变更格式错误: %w", err)
	}
	cfg, ok := s.sessionConfig(sessionID)
	if !ok || cfg.DBType != changes.Product {
		return 0, fmt.Errorf("目标连接已变化，请重新比对")
	}
	table, pg, err := changes.qualifiedTable(cfg)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	gateway, err := s.gateway(ctx, false)
	if err != nil {
		return 0, err
	}
	writer, ok := gateway.client.(tableWriterClient)
	if !ok {
		return 0, fmt.Errorf("请更新 JDBC Agent 后再写入")
	}
	// 网络库使用独立短连接，避免提交 SQL 编辑器会话里尚未结束的事务。
	writerID := sessionID
	if cfg.DBType != "sqlite" && cfg.DBType != "duckdb" {
		writerID = fmt.Sprintf("table-write-%d", time.Now().UnixNano())
		if err := gateway.ConnectDatabase(ctx, writerID, cfg); err != nil {
			return 0, err
		}
		defer func() {
			closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = gateway.CloseDatabase(closeCtx, writerID)
		}()
	}
	catalog, schema := s.objectScope(sessionID, changes.Database, changes.Schema)
	metadata, err := gateway.GetTableSchemaInDatabaseAndSchema(ctx, writerID, catalog, schema, changes.Table)
	if err != nil {
		return 0, err
	}
	req, err := changes.request(table, pg, metadata)
	if err != nil {
		return 0, err
	}
	req.Token, req.SessionId = gateway.token, writerID
	if proto.Size(req) > 3<<20 {
		return 0, fmt.Errorf("写入请求超过 3 MiB，请减少选择的记录后重试")
	}
	result, err := writer.ApplyTableChanges(ctx, req)
	if err != nil {
		return 0, fmt.Errorf("写入未确认，请核对目标表后再试。%s", status.Convert(err).Message())
	}
	return int(result.GetAffected()), nil
}

func (c TableChangeSet) qualifiedTable(cfg config.DatabaseConfig) (string, bool, error) {
	if c.Table == "" || len(c.Columns) == 0 || len(c.Rows) == 0 || len(c.Rows) > MaxTransferRows {
		return "", false, fmt.Errorf("请选择表、字段及 1 至 %d 条记录", MaxTransferRows)
	}
	var scope string
	pg := false
	switch cfg.DBType {
	case "mysql", "mariadb", "percona", "tidb", "oceanbase":
		scope = c.Database
		if scope == "" {
			scope = cfg.Database
		}
	case "postgresql", "kingbase", "opengauss", "timescaledb", "cockroachdb", "yugabytedb":
		if c.Database != "" && c.Database != cfg.Database {
			return "", false, fmt.Errorf("请直接连接目标数据库后再写入")
		}
		scope = c.Schema
		pg = true
	case "sqlite":
		scope = "main"
	case "duckdb":
		scope = c.Schema
		if scope == "" {
			scope = "main"
		}
	default:
		return "", false, fmt.Errorf("该数据库暂不支持导入与同步写入")
	}
	if scope == "" {
		return "", false, fmt.Errorf("请指定目标数据库或 Schema")
	}
	return c.quote(scope) + "." + c.quote(c.Table), pg, nil
}

func (c TableChangeSet) quote(id string) string {
	if config.JDBCDriverID(c.Product) == "mysql" || c.Product == "mariadb" {
		return "`" + escapeMySQLIdentifier(id) + "`"
	}
	return quotePostgreSQLIdentifier(id)
}

func (c TableChangeSet) request(table string, pg bool, meta *config.TableSchema) (*jdbcproto.ApplyTableChangesRequest, error) {
	known := map[string]config.ColumnSchema{}
	var keys []string
	for _, col := range meta.Columns {
		known[col.Name] = col
		if col.IsPrimaryKey {
			keys = append(keys, col.Name)
		}
	}
	if !slices.Equal(keys, c.Keys) {
		return nil, fmt.Errorf("主键信息已变化，请重新比对")
	}
	seen := map[string]bool{}
	var fields, marks []string
	for _, name := range c.Columns {
		col, ok := known[name]
		if !ok || seen[name] || name == "" {
			return nil, fmt.Errorf("目标列 %q 不存在或重复", name)
		}
		switch strings.ToUpper(col.Type) {
		case "BLOB", "BYTEA", "BINARY", "VARBINARY", "LONGVARBINARY", "LONGBLOB", "TINYBLOB", "MEDIUMBLOB":
			return nil, fmt.Errorf("请跳过二进制列 %s", name)
		}
		seen[name] = true
		fields = append(fields, c.quote(name))
		marks = append(marks, "?")
	}
	insert := "INSERT INTO " + table + " (" + strings.Join(fields, ",") + ") VALUES (" + strings.Join(marks, ",") + ")"
	req := &jdbcproto.ApplyTableChangesRequest{Postgres: pg}
	for _, row := range c.Rows {
		if len(row.Values) != len(fields) {
			return nil, fmt.Errorf("第 %d 行列数不匹配", row.Number)
		}
		args := &jdbcproto.Row{}
		bind := func(value *string) {
			if value == nil {
				args.NullIndices = append(args.NullIndices, uint32(len(args.Values)))
				args.Values = append(args.Values, "")
			} else {
				args.Values = append(args.Values, *value)
			}
		}
		sql := insert
		if row.Before == nil {
			for _, value := range row.Values {
				bind(value)
			}
		} else {
			if len(row.Before) != len(fields) || len(keys) == 0 {
				return nil, fmt.Errorf("更新需要原始记录和完整主键")
			}
			for _, key := range keys {
				if !seen[key] {
					return nil, fmt.Errorf("缺少主键列 %s", key)
				}
			}
			var sets, conditions []string
			for i, name := range c.Columns {
				value, old := row.Values[i], row.Before[i]
				if known[name].IsPrimaryKey {
					if value == nil || old == nil || *value != *old {
						return nil, fmt.Errorf("第 %d 行主键为空或已改变", row.Number)
					}
					continue
				}
				if old == nil && value == nil || old != nil && value != nil && *old == *value {
					continue
				}
				sets = append(sets, fields[i]+" = ?")
				bind(value)
			}
			if len(sets) == 0 {
				return nil, fmt.Errorf("第 %d 行没有修改", row.Number)
			}
			// 同时比较快照中的原值，防止覆盖比对之后其他连接修改的数据。
			for i, value := range row.Before {
				if value == nil {
					conditions = append(conditions, fields[i]+" IS NULL")
				} else {
					conditions = append(conditions, fields[i]+" = ?")
					bind(value)
				}
			}
			sql = "UPDATE " + table + " SET " + strings.Join(sets, ",") + " WHERE " + strings.Join(conditions, " AND ")
		}
		req.Changes = append(req.Changes, &jdbcproto.TableChange{Sql: sql, Parameters: args, SourceRow: row.Number})
	}
	return req, nil
}
