package service

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"AHaSSHTools/internal/config"
	"github.com/DATA-DOG/go-sqlmock"
)

func newMockDatabaseService(t *testing.T, dbType, database string) (*DatabaseService, sqlmock.Sqlmock, func()) {
	t.Helper()

	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}

	ds := NewDatabaseService(nil)
	ds.openFunc = func(driverName, dsn string) (*sql.DB, error) {
		return db, nil
	}

	ds.sessionStore["db-test"] = &DatabaseSession{
		ID:        "db-test",
		Config:    config.DatabaseConfig{DBType: dbType, Database: database},
		DB:        db,
		Connected: true,
	}

	cleanup := func() {
		_ = db.Close()
	}

	return ds, mock, cleanup
}

func TestDatabaseService_ExecuteQuery_ExecsNonSelect(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "mysql", "")
	defer cleanup()

	mock.ExpectExec("UPDATE users SET active=1").WillReturnResult(sqlmock.NewResult(0, 3))

	result, err := ds.ExecuteQuery("db-test", "UPDATE users SET active=1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Affected != 3 {
		t.Fatalf("expected affected=3, got %d", result.Affected)
	}
}

func TestDatabaseService_ExecuteQuery_SelectReturnsRows(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "mysql", "")
	defer cleanup()

	rows := sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "alice").AddRow(2, "bob")
	mock.ExpectQuery("SELECT id, name FROM users").WillReturnRows(rows)

	result, err := ds.ExecuteQuery("db-test", "SELECT id, name FROM users")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(result.Rows))
	}
}

func TestDatabaseService_CloseDatabase_RemovesSession(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "mysql", "")
	defer cleanup()

	mock.ExpectClose()

	if err := ds.CloseDatabase("db-test"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := ds.GetSession("db-test"); err == nil {
		t.Fatalf("expected session to be removed")
	}
}

func TestDatabaseServiceCloseAllSessionsClosesGatewaySessions(t *testing.T) {
	gateway := &fakeJdbcGateway{}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	if err := ds.ConnectDatabase("db-a", "localhost", 3306, "u", "p", "mysql", "a"); err != nil {
		t.Fatal(err)
	}
	if err := ds.ConnectDatabase("db-b", "localhost", 3306, "u", "p", "mysql", "b"); err != nil {
		t.Fatal(err)
	}
	if err := ds.CloseAllSessions(); err != nil {
		t.Fatalf("CloseAllSessions: %v", err)
	}
	if got := ds.ListSessions(); len(got) != 0 {
		t.Fatalf("expected no sessions, got %v", got)
	}
	if gateway.closeCalls != 2 {
		t.Fatalf("closeCalls = %d, want 2", gateway.closeCalls)
	}
}

func TestDatabaseServiceDelegatesConnectToJdbcGateway(t *testing.T) {
	gateway := &fakeJdbcGateway{}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	err := ds.ConnectDatabase("db-test", "localhost", 1521, "scott", "tiger", "oracle", "orcl")
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if gateway.lastDBType != "oracle" {
		t.Fatalf("expected oracle, got %s", gateway.lastDBType)
	}
}

func TestDatabaseServiceConnectDatabaseWithProfilePassesDriverProfileID(t *testing.T) {
	gateway := &fakeJdbcGateway{}
	ds := NewDatabaseServiceWithGateway(nil, gateway)

	err := ds.ConnectDatabaseWithProfile("db-test", "localhost", 54321, "system", "secret", "kingbase", "test", "kingbase-9.0.1")
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if gateway.lastConfig.DriverProfileID != "kingbase-9.0.1" {
		t.Fatalf("driver profile ID = %q", gateway.lastConfig.DriverProfileID)
	}
}

func TestDatabaseServiceProductOptions(t *testing.T) {
	for _, tc := range []struct{ kind, requested, want string }{
		{"duckdb", "jdbc:duckdb:/tmp/订单.db", "/tmp/订单.db"},
		{"duckdb", ":memory:", ""},
		{"sqlite", "jdbc:sqlite::memory:", ":memory:"},
		{"clickhouse", "", "default"},
		{"cockroachdb", "", "defaultdb"},
		{"yugabytedb", "", "yugabyte"},
		{"tidb", "sales", "sales"},
	} {
		gateway := &fakeJdbcGateway{}
		ds := NewDatabaseServiceWithGateway(nil, gateway)
		props := map[string]string{"driverProfileID": "selected", "key": "value"}
		if err := ds.TestConnectionWithProperties("host", 123, "username", "password", tc.kind, tc.requested, props); err != nil {
			t.Fatal(err)
		}
		got := gateway.lastConfig
		if got.Database != tc.want || got.DriverProfileID != "selected" || got.Properties["key"] != "value" || got.Properties["driverProfileID"] != "" || props["driverProfileID"] != "selected" {
			t.Fatalf("%s option mismatch", tc.kind)
		}
		if err := ds.ConnectDatabase("test", "host", 123, "username", "password", tc.kind, tc.requested); err != nil {
			t.Fatal(err)
		}
		got = gateway.lastConfig
		if got.Database != tc.want {
			t.Fatalf("%s database %q", tc.kind, got.Database)
		}
		if (tc.kind == "duckdb" || tc.kind == "sqlite") && (got.Host != "" || got.Port != 0 || got.User != "" || got.Password != "") {
			t.Fatalf("%s forwarded credentials", tc.kind)
		}
	}
}

func TestDatabaseServiceTestConnectionUsesGateway(t *testing.T) {
	gateway := &fakeJdbcGateway{}
	ds := NewDatabaseServiceWithGateway(nil, gateway)

	err := ds.TestConnection("db.example", 1521, "scott", "tiger", "oracle", "orcl")
	if err != nil {
		t.Fatalf("test connection failed: %v", err)
	}
	if gateway.connectCalls != 1 || gateway.closeCalls != 1 {
		t.Fatalf("expected temporary gateway session, connect=%d close=%d", gateway.connectCalls, gateway.closeCalls)
	}
	if gateway.lastDBType != "oracle" {
		t.Fatalf("expected oracle gateway config, got %s", gateway.lastDBType)
	}
}

func TestDatabaseServiceTestConnectionAddsMySQLHandshakeTimeouts(t *testing.T) {
	gateway := &fakeJdbcGateway{}
	ds := NewDatabaseServiceWithGateway(nil, gateway)

	if err := ds.TestConnection("db.example", 3306, "root", "secret", "mysql", "app"); err != nil {
		t.Fatal(err)
	}
	if gateway.lastConfig.Properties["connectTimeout"] != "8000" {
		t.Fatalf("unexpected MySQL connect timeout: %+v", gateway.lastConfig.Properties)
	}
	if gateway.lastConfig.Properties["socketTimeout"] != "8000" {
		t.Fatalf("unexpected MySQL socket timeout: %+v", gateway.lastConfig.Properties)
	}
}

func TestDatabaseServiceTestConnectionExplainsMySQLHandshakeTimeout(t *testing.T) {
	gateway := &fakeJdbcGateway{connectErr: context.DeadlineExceeded}
	ds := NewDatabaseServiceWithGateway(nil, gateway)

	err := ds.TestConnection("192.168.121.158", 22306, "root", "secret", "mysql", "")
	var jdbcErr *JDBCError
	if !errors.As(err, &jdbcErr) || jdbcErr.Code != JDBCErrorDBConnectFailed {
		t.Fatalf("expected DB_CONNECT_FAILED, got %v", err)
	}
	for _, expected := range []string{"192.168.121.158:22306", "MySQL 服务端握手", "TCP 代理或端口转发"} {
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("error missing %q: %v", expected, err)
		}
	}
}

func TestDatabaseServiceTestConnectionExplainsMySQLNoPacketsError(t *testing.T) {
	gateway := &fakeJdbcGateway{connectErr: errors.New("Communications link failure: The driver has not received any packets from the server")}
	ds := NewDatabaseServiceWithGateway(nil, gateway)

	err := ds.TestConnection("db.example", 22306, "root", "secret", "mysql", "")
	if err == nil || !strings.Contains(err.Error(), "未收到 MySQL 服务端握手") {
		t.Fatalf("expected MySQL handshake diagnosis, got %v", err)
	}
}

type fakeJdbcGateway struct {
	lastDBType   string
	lastConfig   config.DatabaseConfig
	lastQuery    string
	queries      []string
	queryErr     error
	failContains string
	queryResult  *QueryResult
	tableSchema  *config.TableSchema
	lastSchema   string
	connectCalls int
	closeCalls   int
	connectErr   error
}

func (g *fakeJdbcGateway) ConnectDatabase(ctx context.Context, sessionID string, cfg config.DatabaseConfig) error {
	g.connectCalls++
	g.lastDBType = cfg.DBType
	g.lastConfig = cfg
	return g.connectErr
}

func (g *fakeJdbcGateway) ExecuteQuery(ctx context.Context, sessionID string, query string) (*QueryResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g.lastQuery = query
	g.queries = append(g.queries, query)
	if g.queryErr != nil && (g.failContains == "" || strings.Contains(query, g.failContains)) {
		return nil, g.queryErr
	}
	if g.queryResult != nil {
		return g.queryResult, nil
	}
	return &QueryResult{}, nil
}

func (g *fakeJdbcGateway) ListTables(ctx context.Context, sessionID, database string) ([]string, error) {
	return []string{}, nil
}

func (g *fakeJdbcGateway) ListDatabases(ctx context.Context, sessionID string) ([]string, error) {
	return []string{}, nil
}

func (g *fakeJdbcGateway) GetTableSchema(ctx context.Context, sessionID, table string) (*config.TableSchema, error) {
	if g.tableSchema != nil {
		return g.tableSchema, nil
	}
	return &config.TableSchema{TableName: table}, nil
}

func (g *fakeJdbcGateway) GetTableSchemaInSchema(ctx context.Context, sessionID, schema, table string) (*config.TableSchema, error) {
	g.lastSchema = schema
	return g.GetTableSchema(ctx, sessionID, table)
}

func (g *fakeJdbcGateway) CloseDatabase(ctx context.Context, sessionID string) error {
	g.closeCalls++
	return nil
}

func TestDatabaseServiceGetTableDDLUsesJDBCGatewayForMySQL(t *testing.T) {
	gateway := &fakeJdbcGateway{queryResult: &QueryResult{
		Columns: []string{"Table", "Create Table"},
		Rows:    [][]interface{}{{"users", "CREATE TABLE `users` (`id` bigint NOT NULL)"}},
	}}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	ds.sessionStore["mysql-session"] = &DatabaseSession{
		ID:        "mysql-session",
		Config:    config.DatabaseConfig{DBType: "mysql"},
		Connected: true,
	}

	ddl, err := ds.GetTableDDL("mysql-session", "app", "users")
	if err != nil {
		t.Fatalf("get table DDL failed: %v", err)
	}
	if gateway.lastQuery != "SHOW CREATE TABLE `app`.`users`" {
		t.Fatalf("unexpected query: %s", gateway.lastQuery)
	}
	if ddl.TableName != "users" || ddl.DDL != "CREATE TABLE `users` (`id` bigint NOT NULL)" || ddl.DBType != "mysql" {
		t.Fatalf("unexpected DDL: %+v", ddl)
	}
}

func TestDatabaseServiceGetTableDDLUsesJDBCSchemaForKingbase(t *testing.T) {
	gateway := &fakeJdbcGateway{tableSchema: &config.TableSchema{
		TableName: "users",
		Columns: []config.ColumnSchema{
			{Name: "id", Type: "bigint", Nullable: false, IsPrimaryKey: true},
			{Name: "display_name", Type: "character varying", Nullable: true, ColumnSize: 64, DefaultValue: "'unknown'", HasDefault: true},
		},
	}}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	ds.sessionStore["kingbase-session"] = &DatabaseSession{
		ID:        "kingbase-session",
		Config:    config.DatabaseConfig{DBType: "kingbase"},
		Connected: true,
	}

	ddl, err := ds.GetTableDDL("kingbase-session", "pems", "users")
	if err != nil {
		t.Fatalf("get table DDL failed: %v", err)
	}
	for _, expected := range []string{"CREATE TABLE \"users\"", "\"id\" bigint NOT NULL PRIMARY KEY", "\"display_name\" character varying(64) DEFAULT 'unknown'"} {
		if !strings.Contains(ddl.DDL, expected) {
			t.Fatalf("DDL missing %q: %s", expected, ddl.DDL)
		}
	}
	if ddl.DBType != "kingbase" {
		t.Fatalf("DDL type = %q, want kingbase", ddl.DBType)
	}
}

func TestDatabaseServiceGetTableDDLInSchemaUsesRequestedSchema(t *testing.T) {
	gateway := &fakeJdbcGateway{tableSchema: &config.TableSchema{
		TableName: "users",
		Columns:   []config.ColumnSchema{{Name: "id", Type: "bigint", Nullable: false}},
	}}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	ds.sessionStore["kingbase-session"] = &DatabaseSession{
		ID:        "kingbase-session",
		Config:    config.DatabaseConfig{DBType: "kingbase"},
		Connected: true,
	}

	_, err := ds.GetTableDDLInSchema("kingbase-session", "pems", "archive", "users")
	if err != nil {
		t.Fatalf("get table DDL failed: %v", err)
	}
	if gateway.lastSchema != "archive" {
		t.Fatalf("schema = %q, want archive", gateway.lastSchema)
	}
}

func TestDatabaseServiceGetTableDDLUsesJDBCSchemaForGenericDriver(t *testing.T) {
	gateway := &fakeJdbcGateway{tableSchema: &config.TableSchema{
		TableName: "orders",
		Columns: []config.ColumnSchema{
			{Name: "id", Type: "NUMBER", Nullable: false, IsPrimaryKey: true},
			{Name: "note", Type: "VARCHAR", Nullable: true, ColumnSize: 128},
		},
	}}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	ds.sessionStore["oracle-session"] = &DatabaseSession{
		ID: "oracle-session", Config: config.DatabaseConfig{DBType: "oracle"}, Connected: true,
	}

	ddl, err := ds.GetTableDDLInSchema("oracle-session", "", "APP", "orders")
	if err != nil {
		t.Fatalf("get table DDL failed: %v", err)
	}
	for _, expected := range []string{"CREATE TABLE \"orders\"", "\"id\" NUMBER NOT NULL PRIMARY KEY", "\"note\" VARCHAR(128)"} {
		if !strings.Contains(ddl.DDL, expected) {
			t.Fatalf("DDL missing %q: %s", expected, ddl.DDL)
		}
	}
	if ddl.DBType != "oracle" {
		t.Fatalf("DDL type = %q, want oracle", ddl.DBType)
	}
}

func TestDatabaseService_ListDatabases_MySQL(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "mysql", "")
	defer cleanup()

	rows := sqlmock.NewRows([]string{"Database"}).AddRow("db1").AddRow("db2")
	mock.ExpectQuery("SHOW DATABASES").WillReturnRows(rows)

	result, err := ds.ListDatabases("db-test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 databases, got %d", len(result))
	}
}

func TestDatabaseService_ListDatabases_Postgres(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "postgresql", "postgres")
	defer cleanup()

	rows := sqlmock.NewRows([]string{"datname"}).AddRow("postgres").AddRow("appdb")
	mock.ExpectQuery("SELECT datname FROM pg_database").WillReturnRows(rows)

	result, err := ds.ListDatabases("db-test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 databases, got %d", len(result))
	}
}

func TestDatabaseService_ListTablesInDatabase_MySQL(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "mysql", "")
	defer cleanup()

	rows := sqlmock.NewRows([]string{"Tables_in_appdb"}).AddRow("users").AddRow("orders")
	mock.ExpectQuery("SHOW TABLES FROM `appdb`").WillReturnRows(rows)

	result, err := ds.ListTablesInDatabase("db-test", "appdb")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(result))
	}
}

func TestDatabaseService_ListTablesInDatabase_PostgresCurrent(t *testing.T) {
	ds, mock, cleanup := newMockDatabaseService(t, "postgresql", "appdb")
	defer cleanup()

	rows := sqlmock.NewRows([]string{"tablename"}).AddRow("users")
	mock.ExpectQuery("SELECT tablename FROM pg_tables").WillReturnRows(rows)

	result, err := ds.ListTablesInDatabase("db-test", "appdb")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 table, got %d", len(result))
	}
}

func TestDatabaseServiceExecuteSQLFileRunsPreambleAndStatements(t *testing.T) {
	gateway := &fakeJdbcGateway{queryResult: &QueryResult{Affected: 1}}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	ds.sessionStore["db-1"] = &DatabaseSession{
		ID:        "db-1",
		Config:    config.DatabaseConfig{DBType: "oracle"},
		Connected: true,
	}
	path := filepath.Join(t.TempDir(), "init.sql")
	if err := os.WriteFile(path, []byte("CREATE TABLE t (id number);\nINSERT INTO t VALUES (1);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var first, last SQLFileProgress
	n := 0
	err := ds.ExecuteSQLFile(context.Background(), SQLFileRequest{
		SessionID: "db-1",
		Path:      path,
		Database:  "ORCL",
		Schema:    "PEMS",
	}, func(progress SQLFileProgress) {
		n++
		if n == 1 {
			first = progress
		}
		last = progress
	})
	if err != nil {
		t.Fatalf("ExecuteSQLFile: %v", err)
	}
	if first.SessionID != "db-1" || first.FileSize == 0 || first.Done {
		t.Fatalf("first progress = %+v, want session and file size before done", first)
	}
	if len(gateway.queries) < 3 {
		t.Fatalf("queries = %#v, want preamble + 2 statements", gateway.queries)
	}
	if !strings.Contains(gateway.queries[0], "CURRENT_SCHEMA") {
		t.Fatalf("first query should set schema, got %q", gateway.queries[0])
	}
	if !last.Done || last.Statements != 2 || last.Error != "" {
		t.Fatalf("progress = %+v", last)
	}
}

func TestDatabaseServiceExecuteSQLFileStopsOnFirstError(t *testing.T) {
	gateway := &fakeJdbcGateway{queryErr: errors.New("ORA-00942"), failContains: "SELECT 1"}
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	ds.sessionStore["db-1"] = &DatabaseSession{
		ID:        "db-1",
		Config:    config.DatabaseConfig{DBType: "mysql"},
		Connected: true,
	}
	path := filepath.Join(t.TempDir(), "bad.sql")
	if err := os.WriteFile(path, []byte("SELECT 1;\nSELECT 2;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := ds.ExecuteSQLFile(context.Background(), SQLFileRequest{
		SessionID: "db-1",
		Path:      path,
		Database:  "shop",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "ORA-00942") {
		t.Fatalf("expected first statement error, got %v", err)
	}
	if len(gateway.queries) != 2 {
		t.Fatalf("should stop after preamble + first failure, got %#v", gateway.queries)
	}
}
