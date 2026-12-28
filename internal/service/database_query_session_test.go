package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/service/jdbcproto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type querySessionClient struct {
	managedGatewayClient
	closed []string
}

func (c *querySessionClient) CloseSession(_ context.Context, req *jdbcproto.CloseSessionRequest) (*jdbcproto.CloseSessionResponse, error) {
	c.closed = append(c.closed, req.SessionId)
	return &jdbcproto.CloseSessionResponse{Closed: true}, nil
}

func querySessionDB(t *testing.T, client *querySessionClient, kind string) (*DatabaseService, *managedGatewaySupervisor) {
	t.Helper()
	supervisor := &managedGatewaySupervisor{current: &JDBCAgentConnection{Client: client, Token: "test"}}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(_ context.Context, cfg config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: cfg.DriverProfileID}, nil
	})
	db := NewDatabaseServiceWithGateway(nil, gateway)
	if err := db.ConnectDatabaseWithProfile("main", "localhost", 54321, "test", "", kind, "original", kind+"-test"); err != nil {
		t.Fatal(err)
	}
	return db, supervisor
}

func TestSchemaEditorSession(t *testing.T) {
	for _, kind := range []string{"postgresql", "opengauss", "kingbase", "timescaledb", "greenplum"} {
		t.Run(kind+"/session", func(t *testing.T) { testEditorSession(t, kind) })
		t.Run(kind+"/reject", func(t *testing.T) { testEditorRejectsWrongScope(t, kind) })
	}
}

func TestSchemaEditorRequiresSupportedProductAndSchema(t *testing.T) {
	for _, tc := range []struct{ kind, schema string }{{"mysql", "kbms"}, {"postgresql", " "}, {"opengauss", " "}, {"h2", ""}, {"cockroachdb", "public"}} {
		t.Run(tc.kind, func(t *testing.T) {
			client := &querySessionClient{}
			db, _ := querySessionDB(t, client, tc.kind)
			defer db.CloseAllSessions()
			if id, err := db.OpenQuerySession("main", "postgres", tc.schema); err == nil || id != "" || len(client.openRequests) != 1 {
				t.Fatalf("unexpected editor session %q, err %v", id, err)
			}
		})
	}
}

func testEditorSession(t *testing.T, kind string) {
	client := &querySessionClient{}
	db, supervisor := querySessionDB(t, client, kind)
	client.queryResult = &jdbcproto.QueryResult{Rows: []*jdbcproto.Row{{Values: []string{"postgres", "kbms"}}}}
	id, err := db.OpenQuerySession("main", "postgres", "kbms")
	if err != nil {
		t.Fatal(err)
	}
	defer db.CloseAllSessions()
	if id == "" || id == "main" || len(client.openRequests) != 2 {
		t.Fatalf("expected isolated session: %q", id)
	}
	if r := client.openRequests[1]; r.GetDatabase() != "postgres" || r.GetProfile().GetId() != kind+"-test" {
		t.Fatal("lost selected database or driver")
	}
	sql := "ALTER TABLE k_marketplace_approval ADD COLUMN IF NOT EXISTS approval_type VARCHAR(16) NOT NULL DEFAULT 'PUBLISH'"
	if _, err = db.ExecuteQuery(id, sql); err != nil {
		t.Fatal(err)
	}
	want := []string{`SET search_path TO "kbms"`, "SELECT current_database(), current_schema()", sql}
	check := func(c *querySessionClient) {
		t.Helper()
		if len(c.queryRequests) != len(want) {
			t.Fatalf("request count %d", len(c.queryRequests))
		}
		for i, r := range c.queryRequests {
			if r.SessionId != id || r.Sql != want[i] {
				t.Fatalf("request %d: %v", i, r)
			}
		}
	}
	check(client)
	recovered := &querySessionClient{}
	recovered.queryResult = client.queryResult
	supervisor.restarted = &JDBCAgentConnection{Client: recovered, Token: "restart"}
	client.queryErr = status.Error(codes.Unavailable, "agent stopped")
	if _, err = db.ExecuteQuery(id, sql); err != nil {
		t.Fatal(err)
	}
	check(recovered)
}

func testEditorRejectsWrongScope(t *testing.T, kind string) {
	client := &querySessionClient{}
	db, _ := querySessionDB(t, client, kind)
	defer db.CloseAllSessions()
	for _, scope := range [][]string{{"postgres", "public"}, {"other", "kbms"}, {"postgres", ""}} {
		client.queryResult = &jdbcproto.QueryResult{Rows: []*jdbcproto.Row{{Values: scope}}}
		if id, err := db.OpenQuerySession("main", "postgres", "kbms"); err == nil || id != "" {
			t.Fatal("wrong scope accepted")
		}
	}
	client.queryErr = errors.New("denied")
	if _, err := db.OpenQuerySession("main", "postgres", `a"b`); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("unexpected error %v", err)
	}
	if got := client.queryRequests[len(client.queryRequests)-1].Sql; got != `SET search_path TO "a""b"` {
		t.Fatal(got)
	}
	if len(client.closed) != 4 || len(db.ListSessions()) != 1 {
		t.Fatalf("failed session leaked: %v", client.closed)
	}
}

func TestMissingRelationIsQueryFailure(t *testing.T) {
	var e *JDBCError
	err := MapJDBCAgentError(`rpc error: code = Unknown desc = ERROR: relation "k_marketplace_approval" does not exist`)
	if !errors.As(err, &e) || e.Code != JDBCErrorQueryFailed {
		t.Fatalf("misclassified: %v", err)
	}
}

func TestMySQLEditorDatabaseAndVariables(t *testing.T) {
	for _, kind := range []string{"mysql", "mariadb", "percona", "tidb", "oceanbase"} {
		t.Run(kind, func(t *testing.T) { testMySQLEditorDatabase(t, kind) })
	}
}

func testMySQLEditorDatabase(t *testing.T, kind string) {
	client := &querySessionClient{}
	db, _ := querySessionDB(t, client, kind)
	defer db.CloseAllSessions()
	for _, name := range []string{"demo", "second", "demo"} {
		client.queryResult = &jdbcproto.QueryResult{Rows: []*jdbcproto.Row{{Values: []string{name}}}}
		start := len(client.queryRequests)
		id, err := db.OpenQuerySession("main", name, "")
		if err != nil || id == "" || id == "main" {
			t.Fatalf("opening editor: %q, %v", id, err)
		}
		statements := []string{
			"SET @my_email = 'test@example.invalid'",
			"SELECT id INTO @my_id FROM player WHERE email = @my_email LIMIT 1",
			"SELECT @my_id",
		}
		for _, sql := range statements {
			if _, err := db.ExecuteQuery(id, sql); err != nil {
				t.Fatal(err)
			}
		}
		want := append([]string{"USE `" + name + "`", "SELECT DATABASE()"}, statements...)
		got := client.queryRequests[start:]
		if len(got) != len(want) {
			t.Fatalf("unexpected requests: %v", got)
		}
		for i, r := range got {
			if r.SessionId != id || r.Sql != want[i] {
				t.Fatalf("request %d: %v", i, r)
			}
		}
	}
	if len(db.ListSessions()) != 4 {
		t.Fatal("editors should have separate sessions")
	}
}

func TestMySQLEditorRejectsWrongDatabase(t *testing.T) {
	client := &querySessionClient{}
	db, _ := querySessionDB(t, client, "mysql")
	defer db.CloseAllSessions()
	if id, err := db.OpenQuerySession("main", " ", ""); err == nil || id != "" || len(client.openRequests) != 1 {
		t.Fatal("expected empty database rejection")
	}
	client.queryResult = &jdbcproto.QueryResult{Rows: []*jdbcproto.Row{{Values: []string{"other"}}}}
	if id, err := db.OpenQuerySession("main", "demo", ""); err == nil || id != "" {
		t.Fatal("wrong database accepted")
	}
	client.queryErr = errors.New("denied")
	if id, err := db.OpenQuerySession("main", "de`mo", ""); err == nil || id != "" || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("expected database access error: %v", err)
	}
	if got := client.queryRequests[len(client.queryRequests)-1].Sql; got != "USE `de``mo`" {
		t.Fatal(got)
	}
	if len(client.closed) != 2 || len(db.ListSessions()) != 1 {
		t.Fatal("failed session leaked")
	}
	var mapped *JDBCError
	if !errors.As(MapJDBCAgentError("rpc error: code = Unknown desc = No database selected"), &mapped) || mapped.Code != JDBCErrorQueryFailed {
		t.Fatal("missing database misclassified as connection error")
	}
}

func TestMySQLEditorReconnectDoesNotReplay(t *testing.T) {
	client := &querySessionClient{}
	db, supervisor := querySessionDB(t, client, "mysql")
	defer db.CloseAllSessions()
	client.queryResult = &jdbcproto.QueryResult{Rows: []*jdbcproto.Row{{Values: []string{"demo"}}}}
	id, err := db.OpenQuerySession("main", "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	recovered := &querySessionClient{}
	recovered.queryResult = client.queryResult
	supervisor.restarted = &JDBCAgentConnection{Client: recovered, Token: "restart"}
	client.queryErr = status.Error(codes.Unavailable, "agent stopped")
	if _, err := db.ExecuteQuery(id, "INSERT INTO demo_table VALUES (@my_id)"); err == nil || !strings.Contains(err.Error(), "会话变量") {
		t.Fatalf("expected loss of session state: %v", err)
	}
	if got := recovered.queryRequests; len(got) != 2 || got[0].Sql != "USE `demo`" || got[1].Sql != "SELECT DATABASE()" {
		t.Fatalf("unexpected recovery: %v", got)
	}
}

func TestCrossDatabaseColumnMetadataUsesTemporaryConnection(t *testing.T) {
	for _, kind := range []string{"postgresql", "kingbase", "opengauss"} {
		t.Run(kind, func(t *testing.T) {
			client := &querySessionClient{}
			db, _ := querySessionDB(t, client, kind)
			defer db.CloseAllSessions()
			_, err := db.GetTableSchemaInSchema("main", "other", "qa_a", "sample")
			if err != nil {
				t.Fatal(err)
			}
			if len(client.openRequests) != 2 || client.openRequests[1].GetDatabase() != "other" || len(client.columnRequests) != 1 {
				t.Fatal("未用目标库读取字段")
			}
			id := client.openRequests[1].GetSessionId()
			if id == "main" || client.columnRequests[0].GetSessionId() != id || len(client.closed) != 1 || client.closed[0] != id {
				t.Fatal("临时连接未正确使用或关闭")
			}
		})
	}
}

func TestOpenGaussDDLHintNeverReplays(t *testing.T) {
	for _, kind := range []string{"postgresql", "kingbase", "opengauss"} {
		t.Run(kind, func(t *testing.T) {
			client := &querySessionClient{}
			db, _ := querySessionDB(t, client, kind)
			defer db.CloseAllSessions()
			client.queryErr = status.Error(codes.Unknown, `syntax error at or near "NOT EXISTS"`)
			sql := "alter table demo add column\n if not exists test int"
			_, err := db.ExecuteQuery("main", sql)
			if err == nil || strings.Contains(err.Error(), "字段") != (kind == "opengauss") || len(client.queryRequests) != 1 || client.queryRequests[0].GetSql() != sql {
				t.Fatalf("执行或错误提示异常 %v", err)
			}
		})
	}
}

func TestDatabaseNodeQueryScope(t *testing.T) {
	for _, kind := range []string{"postgresql", "kingbase", "opengauss"} {
		t.Run(kind, func(t *testing.T) {
			client := &querySessionClient{}
			db, _ := querySessionDB(t, client, kind)
			defer db.CloseAllSessions()
			if _, err := db.OpenQuerySession("main", "", ""); err == nil {
				t.Fatal("未指定库和模式")
			}
			client.queryResult = &jdbcproto.QueryResult{Rows: []*jdbcproto.Row{{Values: []string{"original"}}}}
			if _, err := db.OpenQuerySession("main", "other", ""); err == nil || len(client.closed) != 1 {
				t.Fatal("目标库不匹配时必须断开")
			}
			client.queryResult.Rows[0].Values = []string{"other"}
			path := filepath.Join(t.TempDir(), "test.sql")
			if err := os.WriteFile(path, []byte("SELECT 42;"), 0600); err != nil {
				t.Fatal(err)
			}
			err := db.ExecuteSQLFile(t.Context(), SQLFileRequest{SessionID: "main", Database: "other", Path: path}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(client.openRequests) != 3 || len(client.queryRequests) != 3 || len(client.closed) != 2 {
				t.Fatalf("执行次数异常 %v", client.queryRequests)
			}
			opened := client.openRequests[2]
			if opened.Database != "other" || opened.SessionId == "main" || client.closed[1] != opened.SessionId {
				t.Fatal("未隔离目标库")
			}
			for i, want := range []string{"SELECT current_database()", "SELECT 42"} {
				q := client.queryRequests[i+1]
				if q.SessionId != opened.SessionId || q.Sql != want {
					t.Fatalf("未绑定目标库 %v", q)
				}
			}
		})
	}
}
