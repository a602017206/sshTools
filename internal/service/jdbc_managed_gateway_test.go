package service

import (
	"context"
	"errors"
	"testing"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/service/jdbcproto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestManagedJDBCGatewayReconnectsSessionAfterAgentUnavailable(t *testing.T) {
	failedClient := &managedGatewayClient{queryErr: status.Error(codes.Unavailable, "agent stopped")}
	recoveredClient := &managedGatewayClient{queryResult: &jdbcproto.QueryResult{
		Columns: []string{"VALUE"},
		Rows:    []*jdbcproto.Row{{Values: []string{"recovered"}}},
	}}
	supervisor := &managedGatewaySupervisor{
		current:   &JDBCAgentConnection{Client: failedClient, Token: "token-1"},
		restarted: &JDBCAgentConnection{Client: recoveredClient, Token: "token-2"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{
			ID:          "h2-2.2.224",
			DriverClass: "org.h2.Driver",
			URLTemplate: "jdbc:h2:file:{database}",
			InstallPath: "/drivers/h2/2.2.224",
			Jars:        []config.JDBCJar{{Name: "h2.jar"}},
		}, nil
	})
	cfg := config.DatabaseConfig{DBType: "h2", Host: "localhost", Database: "/tmp/recovery"}
	if err := gateway.ConnectDatabase(context.Background(), "recover-session", cfg); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	result, err := gateway.ExecuteQuery(context.Background(), "recover-session", "select 'recovered'")
	if err != nil {
		t.Fatalf("query recovery failed: %v", err)
	}
	if len(result.Rows) != 1 || result.Rows[0][0] != "recovered" {
		t.Fatalf("unexpected recovered result: %+v", result)
	}
	if supervisor.restartCalls != 1 {
		t.Fatalf("expected one supervisor restart, got %d", supervisor.restartCalls)
	}
	if len(recoveredClient.openRequests) != 1 {
		t.Fatalf("expected session to reopen once, got %d", len(recoveredClient.openRequests))
	}
	reopened := recoveredClient.openRequests[0]
	if reopened.GetSessionId() != "recover-session" || reopened.GetDatabase() != "/tmp/recovery" {
		t.Fatalf("session config was not restored: %+v", reopened)
	}
	if recoveredClient.queryCalls != 1 {
		t.Fatalf("expected original query to retry once, got %d", recoveredClient.queryCalls)
	}
}

func TestManagedJDBCProductScopes(t *testing.T) {
	for _, tc := range []struct{ kind, db, schema, catalog, wantSchema, preamble string }{
		{"clickhouse", "events", "", "", "events", "USE `events`"},
		{"tidb", "orders", "", "orders", "", "USE `orders`"},
		{"duckdb", "ledger", "finance", "", "finance", `SET search_path TO "finance"`},
		{"sqlite", "main", "", "", "", ""},
		{"cockroachdb", "defaultdb", "", "", "public", ""},
		{"yugabytedb", "yugabyte", "shop", "", "shop", `SET search_path TO "shop"`},
	} {
		gateway := NewManagedJDBCGateway(nil)
		gateway.sessions["test"] = config.DatabaseConfig{DBType: tc.kind}
		catalog, schema := gateway.objectScope("test", tc.db, tc.schema)
		if catalog != tc.catalog || schema != tc.wantSchema {
			t.Errorf("%s got %q %q", tc.kind, catalog, schema)
		}
		if got := SQLFilePreamble(tc.kind, tc.db, tc.schema); got != tc.preamble {
			t.Errorf("%s got %q", tc.kind, got)
		}
	}
}

func TestManagedJDBCGatewayListsMySQLDatabasesThroughQuery(t *testing.T) {
	client := &managedGatewayClient{queryResult: &jdbcproto.QueryResult{
		Columns: []string{"Database"},
		Rows: []*jdbcproto.Row{
			{Values: []string{"information_schema"}},
			{Values: []string{"app"}},
		},
	}}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "mysql", DriverClass: "com.mysql.cj.jdbc.Driver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "mysql-session", config.DatabaseConfig{DBType: "mysql"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	databases, err := gateway.ListDatabases(context.Background(), "mysql-session")
	if err != nil {
		t.Fatalf("list databases failed: %v", err)
	}
	if len(databases) != 2 || databases[0] != "information_schema" || databases[1] != "app" {
		t.Fatalf("unexpected databases: %v", databases)
	}
	if len(client.queryRequests) != 1 || client.queryRequests[0].GetSql() != "SHOW DATABASES" {
		t.Fatalf("unexpected database query: %+v", client.queryRequests)
	}
}

func TestManagedJDBCGatewayListsKingbaseDatabasesThroughPostgreSQLCatalog(t *testing.T) {
	client := &managedGatewayClient{queryResult: &jdbcproto.QueryResult{
		Columns: []string{"datname"},
		Rows: []*jdbcproto.Row{
			{Values: []string{"kingbase"}},
			{Values: []string{"application"}},
		},
	}}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "kingbase", DriverClass: "com.kingbase8.Driver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "kingbase-session", config.DatabaseConfig{DBType: "kingbase"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	databases, err := gateway.ListDatabases(context.Background(), "kingbase-session")
	if err != nil {
		t.Fatalf("list databases failed: %v", err)
	}
	if len(databases) != 2 || databases[0] != "kingbase" || databases[1] != "application" {
		t.Fatalf("unexpected databases: %v", databases)
	}
	if len(client.queryRequests) != 1 || client.queryRequests[0].GetSql() != "SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname" {
		t.Fatalf("unexpected database query: %+v", client.queryRequests)
	}
}

func TestManagedJDBCGatewayListsPostgreSQLSchemaObjectsWithoutCatalog(t *testing.T) {
	client := &managedGatewayClient{}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "postgresql", DriverClass: "org.postgresql.Driver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "postgres-session", config.DatabaseConfig{DBType: "postgresql", Database: "postgres"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	if _, err := gateway.ListObjects(context.Background(), "postgres-session", "appdb", "business", []string{"TABLE"}); err != nil {
		t.Fatalf("list objects failed: %v", err)
	}

	if len(client.openRequests) != 2 {
		t.Fatalf("open requests = %d, want primary connection plus metadata connection", len(client.openRequests))
	}
	if got := client.openRequests[1].GetDatabase(); got != "appdb" {
		t.Fatalf("metadata database = %q, want appdb", got)
	}
	if client.tablesRequest == nil {
		t.Fatal("expected ListTables request")
	}
	if got := client.tablesRequest.GetSessionId(); got == "postgres-session" {
		t.Fatal("metadata request must use the target database session")
	}
	if got := client.tablesRequest.GetCatalog(); got != "" {
		t.Fatalf("catalog = %q, want empty for PostgreSQL schema metadata", got)
	}
	if got := client.tablesRequest.GetSchema(); got != "business" {
		t.Fatalf("schema = %q, want business", got)
	}
}

func TestManagedJDBCGatewayReopensSessionAfterOracleClosedConnection(t *testing.T) {
	client := &managedGatewayClient{
		columnErr: status.Error(codes.Unknown, "ORA-17008: 已关闭连接"),
	}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "oracle", DriverClass: "oracle.jdbc.OracleDriver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "oracle-session", config.DatabaseConfig{DBType: "oracle", Database: "pdb"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	if _, err := gateway.GetTableSchemaInDatabaseAndSchema(context.Background(), "oracle-session", "pdb", "PEMS", "DW_CP_CONTROL_TYPE"); err != nil {
		t.Fatalf("schema recovery failed: %v", err)
	}
	if supervisor.restartCalls != 0 {
		t.Fatalf("stale Oracle session should reopen without restarting the agent, got %d restarts", supervisor.restartCalls)
	}
	if client.columnCalls != 2 {
		t.Fatalf("expected ListColumns to retry once after reconnect, got %d", client.columnCalls)
	}
	if len(client.openRequests) != 2 {
		t.Fatalf("expected original connect plus session reopen, got %d open requests", len(client.openRequests))
	}
}

func TestManagedJDBCGatewayReopensSessionAfterKingbaseIdleDisconnect(t *testing.T) {
	client := &managedGatewayClient{
		columnErr: status.Error(codes.Unknown, "This _connection has been closed."),
	}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "kingbase", DriverClass: "com.kingbase8.Driver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "kingbase-session", config.DatabaseConfig{DBType: "kingbase", Database: "rpms"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	if _, err := gateway.GetTableSchemaInDatabaseAndSchema(context.Background(), "kingbase-session", "rpms", "public", "app_advertisement"); err != nil {
		t.Fatalf("schema recovery failed: %v", err)
	}
	if client.columnCalls != 2 || len(client.openRequests) != 2 {
		t.Fatalf("expected one reopen and one retry, got %d calls and %d opens", client.columnCalls, len(client.openRequests))
	}
}

func TestManagedJDBCGatewayReportsConnectionLostWhenReopenFails(t *testing.T) {
	client := &managedGatewayClient{
		columnErr:    status.Error(codes.Unknown, "This _connection has been closed."),
		openErrAfter: 1,
		openErr:      status.Error(codes.Unknown, "Connection refused"),
	}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "kingbase", DriverClass: "com.kingbase8.Driver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "kingbase-session", config.DatabaseConfig{DBType: "kingbase", Database: "rpms"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	_, err := gateway.GetTableSchemaInDatabaseAndSchema(context.Background(), "kingbase-session", "rpms", "public", "app_advertisement")
	var jdbcErr *JDBCError
	if !errors.As(err, &jdbcErr) || jdbcErr.Code != JDBCErrorConnectionLost {
		t.Fatalf("expected CONNECTION_LOST, got %v", err)
	}
}

func TestManagedJDBCGatewayClearsOracleCatalogForMetadata(t *testing.T) {
	client := &managedGatewayClient{}
	supervisor := &managedGatewaySupervisor{
		current: &JDBCAgentConnection{Client: client, Token: "token"},
	}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "oracle", DriverClass: "oracle.jdbc.OracleDriver"}, nil
	})
	if err := gateway.ConnectDatabase(context.Background(), "oracle-session", config.DatabaseConfig{DBType: "oracle", Database: "pdb"}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	if _, err := gateway.GetTableSchemaInDatabaseAndSchema(context.Background(), "oracle-session", "pdb", "HR", "USERS"); err != nil {
		t.Fatalf("get schema failed: %v", err)
	}
	if len(client.columnRequests) != 1 {
		t.Fatalf("expected one listColumns call, got %d", len(client.columnRequests))
	}
	req := client.columnRequests[0]
	if req.GetCatalog() != "" {
		t.Fatalf("oracle catalog should be cleared, got %q", req.GetCatalog())
	}
	if req.GetSchema() != "HR" || req.GetTable() != "USERS" {
		t.Fatalf("unexpected schema request: %+v", req)
	}
}

type managedGatewaySupervisor struct {
	current      *JDBCAgentConnection
	restarted    *JDBCAgentConnection
	restartCalls int
}

func (s *managedGatewaySupervisor) Client(context.Context) (*JDBCAgentConnection, error) {
	return s.current, nil
}

func (s *managedGatewaySupervisor) Restart(context.Context) (*JDBCAgentConnection, error) {
	s.restartCalls++
	s.current = s.restarted
	return s.restarted, nil
}

type managedGatewayClient struct {
	openRequests   []*jdbcproto.OpenSessionRequest
	openErrAfter   int
	openErr        error
	queryRequests  []*jdbcproto.ExecuteQueryRequest
	columnRequests []*jdbcproto.ListColumnsRequest
	tablesRequest  *jdbcproto.ListTablesRequest
	queryErr       error
	columnErr      error
	queryResult    *jdbcproto.QueryResult
	queryCalls     int
	columnCalls    int
}

func (c *managedGatewayClient) OpenSession(_ context.Context, request *jdbcproto.OpenSessionRequest) (*jdbcproto.OpenSessionResponse, error) {
	c.openRequests = append(c.openRequests, request)
	if c.openErr != nil && len(c.openRequests) > c.openErrAfter {
		return nil, c.openErr
	}
	return &jdbcproto.OpenSessionResponse{SessionId: request.GetSessionId()}, nil
}

func (c *managedGatewayClient) ExecuteQuery(_ context.Context, request *jdbcproto.ExecuteQueryRequest) (*jdbcproto.QueryResult, error) {
	c.queryCalls++
	c.queryRequests = append(c.queryRequests, request)
	if c.queryErr != nil {
		return nil, c.queryErr
	}
	if c.queryResult != nil {
		return c.queryResult, nil
	}
	return &jdbcproto.QueryResult{}, nil
}

func (c *managedGatewayClient) ListSchemas(context.Context, *jdbcproto.ListSchemasRequest) (*jdbcproto.ListSchemasResponse, error) {
	return &jdbcproto.ListSchemasResponse{}, nil
}

func (c *managedGatewayClient) ListRoutines(context.Context, *jdbcproto.ListRoutinesRequest) (*jdbcproto.ListRoutinesResponse, error) {
	return &jdbcproto.ListRoutinesResponse{}, nil
}

func (c *managedGatewayClient) ListTables(_ context.Context, request *jdbcproto.ListTablesRequest) (*jdbcproto.ListTablesResponse, error) {
	c.tablesRequest = request
	return &jdbcproto.ListTablesResponse{}, nil
}

func (c *managedGatewayClient) ListColumns(_ context.Context, request *jdbcproto.ListColumnsRequest) (*jdbcproto.ListColumnsResponse, error) {
	c.columnCalls++
	c.columnRequests = append(c.columnRequests, request)
	if c.columnErr != nil && c.columnCalls == 1 {
		return nil, c.columnErr
	}
	return &jdbcproto.ListColumnsResponse{}, nil
}

func (c *managedGatewayClient) CloseSession(context.Context, *jdbcproto.CloseSessionRequest) (*jdbcproto.CloseSessionResponse, error) {
	return &jdbcproto.CloseSessionResponse{Closed: true}, nil
}
