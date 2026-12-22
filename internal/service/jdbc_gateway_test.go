package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/service/jdbcproto"
)

func TestJdbcGatewayConnectDatabaseOpensAgentSession(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "secret")
	profile := config.JDBCDriverProfile{
		ID:          "h2-2.2.224",
		DriverClass: "org.h2.Driver",
		URLTemplate: "jdbc:h2:mem:{database}",
		InstallPath: "/tmp/h2",
		Jars:        []config.JDBCJar{{Name: "h2.jar"}},
	}
	gateway.SetProfileResolver(func(ctx context.Context, cfg config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return profile, nil
	})

	err := gateway.ConnectDatabase(context.Background(), "db-test", config.DatabaseConfig{
		DBType:          "h2",
		Database:        "testdb",
		DriverProfileID: "h2-2.2.224",
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if client.openRequest.GetSessionId() != "db-test" {
		t.Fatalf("unexpected session id: %s", client.openRequest.GetSessionId())
	}
	if client.openRequest.GetProfile().GetDriverClass() != "org.h2.Driver" {
		t.Fatalf("unexpected driver class: %s", client.openRequest.GetProfile().GetDriverClass())
	}
	if len(client.openRequest.GetProfile().GetJarPaths()) != 1 {
		t.Fatalf("expected jar path")
	}
}

func TestJdbcGatewayUsesOracleSIDTemplateAndHidesInternalConnectionMode(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "secret")
	profile := config.JDBCDriverProfile{
		ID:          "oracle-23",
		DriverClass: "oracle.jdbc.OracleDriver",
		URLTemplate: "jdbc:oracle:thin:@//{host}:{port}/{database}",
		InstallPath: "/tmp/oracle",
		Jars:        []config.JDBCJar{{Name: "ojdbc11.jar"}},
	}
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return profile, nil
	})

	err := gateway.ConnectDatabase(context.Background(), "oracle-sid", config.DatabaseConfig{
		DBType:   "oracle",
		Host:     "db.example",
		Port:     1521,
		Database: "ORCL",
		Properties: map[string]string{
			"oracleConnectionMode": "sid",
		},
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if got, want := client.openRequest.GetProfile().GetUrlTemplate(), "jdbc:oracle:thin:@{host}:{port}:{database}"; got != want {
		t.Fatalf("Oracle SID URL template = %q, want %q", got, want)
	}
	if _, exists := client.openRequest.GetProperties()["oracleConnectionMode"]; exists {
		t.Fatal("internal Oracle connection mode must not be passed to the JDBC driver")
	}
}

func TestJdbcGatewayExecuteQueryConvertsRows(t *testing.T) {
	client := &fakeJdbcAgentClient{
		queryResult: &jdbcproto.QueryResult{
			Columns: []string{"ID", "NAME"},
			Rows: []*jdbcproto.Row{
				{Values: []string{"1", "ok"}},
			},
			Affected: 0,
		},
	}
	gateway := NewJdbcGatewayService(client, "secret")

	result, err := gateway.ExecuteQuery(context.Background(), "db-test", "select 1")
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if result.Columns[0] != "ID" || result.Rows[0][1] != "ok" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestJdbcGatewayPreservesNullAndEmptyText(t *testing.T) {
	client := &fakeJdbcAgentClient{queryResult: &jdbcproto.QueryResult{
		Rows: []*jdbcproto.Row{{Values: []string{"", "", "ok"}, NullIndices: []uint32{1, 99}}},
	}}
	result, err := NewJdbcGatewayService(client, "secret").ExecuteQuery(context.Background(), "db-test", "SELECT '', NULL, 'ok'")
	if err != nil {
		t.Fatal(err)
	}
	if row := result.Rows[0]; row[0] != "" || row[1] != nil || row[2] != "ok" {
		t.Fatalf("row %#v", row)
	}
}

func TestJdbcGatewayExecuteQueryStripsTrailingSemicolons(t *testing.T) {
	client := &fakeJdbcAgentClient{
		queryResult: &jdbcproto.QueryResult{Columns: []string{"ID"}},
	}
	gateway := NewJdbcGatewayService(client, "secret")

	if _, err := gateway.ExecuteQuery(context.Background(), "db-test", "SELECT * FROM \"T\" FETCH FIRST 100 ROWS ONLY;\n"); err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if client.querySQL != `SELECT * FROM "T" FETCH FIRST 100 ROWS ONLY` {
		t.Fatalf("expected trailing semicolon stripped, got %q", client.querySQL)
	}
}

func TestSanitizeJDBCSQL(t *testing.T) {
	if got := sanitizeJDBCSQL("  select 1; ; "); got != "select 1" {
		t.Fatalf("unexpected sanitize result: %q", got)
	}
}

func TestSanitizeOracleExecutableSQLStripsEnableAndStorageClauses(t *testing.T) {
	input := `
CREATE TABLE "DW_CP_CONTROL_DISPATCH_THRESHOLD" (
  "ID_" NUMBER(19,0) NOT NULL ENABLE,
  "CONTROL_NAME" VARCHAR2(200) NOT NULL ENABLE,
  CONSTRAINT "PK_THRESHOLD" PRIMARY KEY ("ID_")
  USING INDEX TABLESPACE "USERS" ENABLE
) SEGMENT CREATION IMMEDIATE
PCTFREE 10 TABLESPACE "USERS"
/
`
	got := sanitizeOracleExecutableSQL(input)
	if strings.Contains(got, "ENABLE") {
		t.Fatalf("ENABLE should be stripped for JDBC execution, got %q", got)
	}
	if strings.Contains(got, "SEGMENT CREATION") || strings.Contains(got, "PCTFREE") {
		t.Fatalf("physical storage clauses should be stripped, got %q", got)
	}
	if strings.HasSuffix(strings.TrimSpace(got), "/") {
		t.Fatalf("SQL*Plus slash should be stripped, got %q", got)
	}
	if !strings.Contains(got, `"ID_" NUMBER(19,0) NOT NULL`) {
		t.Fatalf("column definition should remain, got %q", got)
	}
}

func TestJdbcGatewayMapsDriverMissingError(t *testing.T) {
	client := &fakeJdbcAgentClient{openErr: errors.New("DRIVER_MISSING: h2")}
	gateway := NewJdbcGatewayService(client, "secret")

	gateway.SetProfileResolver(func(ctx context.Context, cfg config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{}, errors.New("DRIVER_MISSING: h2")
	})

	err := gateway.ConnectDatabase(context.Background(), "db-test", config.DatabaseConfig{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var jdbcErr *JDBCError
	if !errors.As(err, &jdbcErr) {
		t.Fatalf("expected JDBCError, got %T", err)
	}
	if jdbcErr.Code != "DRIVER_MISSING" {
		t.Fatalf("unexpected code: %s", jdbcErr.Code)
	}
}

type fakeJdbcAgentClient struct {
	openRequest     *jdbcproto.OpenSessionRequest
	columnsRequest  *jdbcproto.ListColumnsRequest
	columnsResult   *jdbcproto.ListColumnsResponse
	schemasRequest  *jdbcproto.ListSchemasRequest
	tablesRequest   *jdbcproto.ListTablesRequest
	routinesRequest *jdbcproto.ListRoutinesRequest
	querySQL        string
	queryResult     *jdbcproto.QueryResult
	openErr         error
	routinesErr     error
}

func (f *fakeJdbcAgentClient) OpenSession(ctx context.Context, request *jdbcproto.OpenSessionRequest) (*jdbcproto.OpenSessionResponse, error) {
	f.openRequest = request
	if f.openErr != nil {
		return nil, f.openErr
	}
	return &jdbcproto.OpenSessionResponse{SessionId: request.GetSessionId()}, nil
}

func (f *fakeJdbcAgentClient) ExecuteQuery(ctx context.Context, request *jdbcproto.ExecuteQueryRequest) (*jdbcproto.QueryResult, error) {
	f.querySQL = request.GetSql()
	if f.queryResult != nil {
		return f.queryResult, nil
	}
	return &jdbcproto.QueryResult{}, nil
}

func (f *fakeJdbcAgentClient) ListSchemas(ctx context.Context, request *jdbcproto.ListSchemasRequest) (*jdbcproto.ListSchemasResponse, error) {
	f.schemasRequest = request
	return &jdbcproto.ListSchemasResponse{Schemas: []string{"PUBLIC"}}, nil
}

func (f *fakeJdbcAgentClient) ListRoutines(ctx context.Context, request *jdbcproto.ListRoutinesRequest) (*jdbcproto.ListRoutinesResponse, error) {
	f.routinesRequest = request
	if f.routinesErr != nil {
		return nil, f.routinesErr
	}
	return &jdbcproto.ListRoutinesResponse{}, nil
}

func (f *fakeJdbcAgentClient) ListTables(ctx context.Context, request *jdbcproto.ListTablesRequest) (*jdbcproto.ListTablesResponse, error) {
	f.tablesRequest = request
	return &jdbcproto.ListTablesResponse{}, nil
}

func (f *fakeJdbcAgentClient) ListColumns(ctx context.Context, request *jdbcproto.ListColumnsRequest) (*jdbcproto.ListColumnsResponse, error) {
	f.columnsRequest = request
	if f.columnsResult != nil {
		return f.columnsResult, nil
	}
	return &jdbcproto.ListColumnsResponse{}, nil
}

func TestJdbcGatewayGetTableSchemaInSchemaPassesSchemaToAgent(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "test-token")

	_, err := gateway.GetTableSchemaInSchema(context.Background(), "session-1", "pems", "users")
	if err != nil {
		t.Fatalf("get table schema failed: %v", err)
	}
	if client.columnsRequest == nil {
		t.Fatal("expected ListColumns request")
	}
	if client.columnsRequest.GetSchema() != "pems" {
		t.Fatalf("schema = %q, want pems", client.columnsRequest.GetSchema())
	}
}

func TestJdbcGatewayGetTableSchemaInSchemaMapsColumnDescription(t *testing.T) {
	client := &fakeJdbcAgentClient{columnsResult: &jdbcproto.ListColumnsResponse{
		Columns: []*jdbcproto.Column{{
			Name:        "amount",
			Type:        "DECIMAL",
			ColumnSize:  12,
			Description: "订单金额",
		}},
	}}
	gateway := NewJdbcGatewayService(client, "test-token")

	schema, err := gateway.GetTableSchemaInSchema(context.Background(), "session-1", "public", "orders")
	if err != nil {
		t.Fatalf("get table schema failed: %v", err)
	}
	if len(schema.Columns) != 1 {
		t.Fatalf("columns = %d, want 1", len(schema.Columns))
	}
	if got := schema.Columns[0].Description; got != "订单金额" {
		t.Fatalf("description = %q, want 订单金额", got)
	}
}

func TestJdbcGatewayGetTableSchemaInDatabaseAndSchemaPassesCatalogToAgent(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "test-token")

	_, err := gateway.GetTableSchemaInDatabaseAndSchema(context.Background(), "session-1", "information_schema", "", "tables")
	if err != nil {
		t.Fatalf("get table schema failed: %v", err)
	}
	if client.columnsRequest.GetCatalog() != "information_schema" {
		t.Fatalf("catalog = %q, want information_schema", client.columnsRequest.GetCatalog())
	}
}

func TestJdbcGatewayListSchemasPassesCatalogToAgent(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "test-token")

	schemas, err := gateway.ListSchemas(context.Background(), "session-1", "app")
	if err != nil {
		t.Fatalf("list schemas failed: %v", err)
	}
	if len(schemas) != 1 || schemas[0] != "PUBLIC" {
		t.Fatalf("schemas = %v", schemas)
	}
	if client.schemasRequest.GetCatalog() != "app" {
		t.Fatalf("catalog = %q, want app", client.schemasRequest.GetCatalog())
	}
}

func TestJdbcGatewayListObjectsPassesTypesToAgent(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "test-token")

	_, err := gateway.ListObjects(context.Background(), "session-1", "app", "PUBLIC", []string{"VIEW"})
	if err != nil {
		t.Fatalf("list objects failed: %v", err)
	}
	if got := client.tablesRequest.GetTypes(); len(got) != 1 || got[0] != "VIEW" {
		t.Fatalf("types = %v, want [VIEW]", got)
	}
}

func TestJdbcGatewayListRoutinesPassesFunctionKindToAgent(t *testing.T) {
	client := &fakeJdbcAgentClient{}
	gateway := NewJdbcGatewayService(client, "test-token")
	_, err := gateway.ListRoutines(context.Background(), "session-1", "app", "PUBLIC", true)
	if err != nil {
		t.Fatalf("list routines failed: %v", err)
	}
	if !client.routinesRequest.GetFunctions() {
		t.Fatal("expected function request")
	}
}

func TestJdbcGatewayListRoutinesTreatsOldAgentAsEmpty(t *testing.T) {
	client := &fakeJdbcAgentClient{routinesErr: status.Error(codes.Unimplemented, "Method not found")}
	gateway := NewJdbcGatewayService(client, "test-token")

	routines, err := gateway.ListRoutines(context.Background(), "session-1", "app", "", false)
	if err != nil {
		t.Fatalf("list routines failed: %v", err)
	}
	if len(routines) != 0 {
		t.Fatalf("routines = %v, want empty", routines)
	}
}

func (f *fakeJdbcAgentClient) CloseSession(ctx context.Context, request *jdbcproto.CloseSessionRequest) (*jdbcproto.CloseSessionResponse, error) {
	return &jdbcproto.CloseSessionResponse{Closed: true}, nil
}
