package service

import (
	"context"
	"slices"
	"strings"
	"testing"

	"AHaSSHTools/internal/config"
	"AHaSSHTools/internal/service/jdbcproto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func transferFixture() (TableChangeSet, *config.TableSchema) {
	return TableChangeSet{
			Product: "postgresql", Database: "shop", Schema: `a"b`, Table: "order", Columns: []string{"id", "title", "text"}, Keys: []string{"id"},
			Rows: []TransferChange{
				{Number: 7, Values: []*string{tableValue("1"), tableValue("O'Reilly"), nil}},
				{Number: 8, Values: []*string{tableValue("2"), nil, tableValue("new")}, Before: []*string{tableValue("2"), tableValue("old"), nil}},
			},
		}, &config.TableSchema{Columns: []config.ColumnSchema{
			{Name: "id", IsPrimaryKey: true}, {Name: "title", Nullable: true}, {Name: "text", Nullable: true},
		}}
}

func TestTableChangeRequestBindsValuesAndChecksSnapshot(t *testing.T) {
	c, meta := transferFixture()
	table, pg, err := c.qualifiedTable(config.DatabaseConfig{DBType: c.Product, Database: c.Database})
	if err != nil || table != `"a""b"."order"` || !pg {
		t.Fatalf("%s %v %v", table, pg, err)
	}
	request, err := c.request(table, pg, meta)
	if err != nil {
		t.Fatal(err)
	}
	first, second := request.Changes[0], request.Changes[1]
	if !request.Postgres || first.SourceRow != 7 || strings.Contains(first.Sql, "Reilly") || !slices.Equal(first.Parameters.Values, []string{"1", "O'Reilly", ""}) || !slices.Equal(first.Parameters.NullIndices, []uint32{2}) {
		t.Fatalf("insert %v", first)
	}
	if second.Sql != `UPDATE "a""b"."order" SET "title" = ?,"text" = ? WHERE "id" = ? AND "title" = ? AND "text" IS NULL` || !slices.Equal(second.Parameters.Values, []string{"", "new", "2", "old"}) || !slices.Equal(second.Parameters.NullIndices, []uint32{0}) {
		t.Fatalf("update %v", second)
	}
}

func TestTableChangeRequestRefusesUnsafeUpdates(t *testing.T) {
	for _, change := range []func(*TableChangeSet, *config.TableSchema){
		func(c *TableChangeSet, _ *config.TableSchema) { c.Keys = nil },
		func(c *TableChangeSet, _ *config.TableSchema) { c.Columns[0] = "unknown" },
		func(c *TableChangeSet, _ *config.TableSchema) { c.Columns[2] = "title" },
		func(c *TableChangeSet, _ *config.TableSchema) { c.Rows[1].Before[0] = nil },
		func(c *TableChangeSet, _ *config.TableSchema) { c.Rows[1].Before[0] = tableValue("3") },
		func(c *TableChangeSet, _ *config.TableSchema) { c.Rows[1].Before = c.Rows[1].Values },
		func(c *TableChangeSet, _ *config.TableSchema) { c.Rows[0].Values = nil },
		func(_ *TableChangeSet, m *config.TableSchema) { m.Columns[1].Type = "BYTEA" },
	} {
		c, m := transferFixture()
		change(&c, m)
		if _, err := c.request("orders", true, m); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}

func TestTableTransferTargetScope(t *testing.T) {
	c, _ := transferFixture()
	for _, kind := range []string{"clickhouse", "doris", "starrocks", "postgresql"} {
		if _, _, err := c.qualifiedTable(config.DatabaseConfig{DBType: kind, Database: "other"}); err == nil {
			t.Errorf("accepted %s", kind)
		}
	}
	for _, kind := range []string{"mariadb", "tidb", "mysql", "oceanbase"} {
		c.Product = kind
		c.Table = "a`b"
		if table, _, err := c.qualifiedTable(config.DatabaseConfig{DBType: kind}); err != nil || table != "`shop`.`a``b`" {
			t.Errorf("%s table %s err %v", kind, table, err)
		}
	}
}

type interruptedTableWriter struct {
	managedGatewayClient
	writes []*jdbcproto.ApplyTableChangesRequest
	closed []string
}

func (c *interruptedTableWriter) ListColumns(_ context.Context, request *jdbcproto.ListColumnsRequest) (*jdbcproto.ListColumnsResponse, error) {
	c.columnRequests = append(c.columnRequests, request)
	return &jdbcproto.ListColumnsResponse{Columns: []*jdbcproto.Column{{Name: "id", PrimaryKey: true}}}, nil
}

func (c *interruptedTableWriter) ApplyTableChanges(_ context.Context, req *jdbcproto.ApplyTableChangesRequest) (*jdbcproto.QueryResult, error) {
	c.writes = append(c.writes, req)
	return nil, status.Error(codes.Unavailable, "lost reply")
}

func (c *interruptedTableWriter) CloseSession(_ context.Context, req *jdbcproto.CloseSessionRequest) (*jdbcproto.CloseSessionResponse, error) {
	c.closed = append(c.closed, req.SessionId)
	return &jdbcproto.CloseSessionResponse{Closed: true}, nil
}

func TestTableTransferUsesIsolatedSessionAndNeverReplaysUnconfirmedWrite(t *testing.T) {
	client := &interruptedTableWriter{}
	supervisor := &managedGatewaySupervisor{current: &JDBCAgentConnection{Client: client, Token: "token"}}
	gateway := NewManagedJDBCGateway(supervisor)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		return config.JDBCDriverProfile{ID: "mysql", DriverClass: "com.mysql.cj.jdbc.Driver"}, nil
	})
	gateway.sessions["editor"] = config.DatabaseConfig{DBType: "mysql", Database: "source"}
	payload := `{"product":"mysql","database":"archive","table":"orders","columns":["id"],"keys":["id"],"rows":[{"number":1,"values":["9"]}]}`
	if _, err := gateway.ApplyTableRows("editor", payload); err == nil || !strings.Contains(err.Error(), "写入未确认") {
		t.Fatalf("missing uncertainty warning %v", err)
	}
	if len(client.openRequests) != 1 || len(client.writes) != 1 || len(client.closed) != 1 || len(client.columnRequests) != 1 || supervisor.restartCalls != 0 {
		t.Fatal("unexpected retry or missing cleanup")
	}
	id := client.writes[0].SessionId
	if id == "editor" || id == "" || client.openRequests[0].SessionId != id || client.closed[0] != id || client.columnRequests[0].SessionId != id || client.columnRequests[0].Catalog != "archive" {
		t.Fatal("writer connection and metadata must target a separate session")
	}
	if client.writes[0].Token != "token" || !strings.Contains(client.writes[0].Changes[0].Sql, "`archive`.`orders`") {
		t.Fatal("incorrect target")
	}
}
