//go:build integration

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"AHaSSHTools/internal/config"
)

// JDBC_TEST_DRIVERS points to a directory containing the two manifest JARs.
func TestJDBCFileProfiles(t *testing.T) {
	jars := os.Getenv("JDBC_TEST_DRIVERS")
	if jars == "" {
		t.Skip("set JDBC_TEST_DRIVERS to run local SQLite and DuckDB integration")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Fatal(err)
	}
	manager := NewAgentProcessManager(nil, AgentProcessConfig{JavaPath: java, AgentJar: os.Getenv("JDBC_AGENT_JAR")})
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	handle, err := manager.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Stop()
	client, closeClient, err := NewGRPCJdbcAgentClient(ctx, "127.0.0.1", handle.Port)
	if err != nil {
		t.Fatal(err)
	}
	defer closeClient()
	gateway := NewManagedJDBCGateway(&managedGatewaySupervisor{current: &JDBCAgentConnection{Client: client, Token: handle.Token}})
	root := t.TempDir()
	paths := NewJDBCPaths(root)
	catalog := NewDriverCatalogService(filepath.Join(root, "manifest.json"), paths.DriversDir)
	// 通过回环地址复用安装、摘要校验和目录布局，不依赖外部网络。
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	installer := NewDriverInstallService(paths)
	installer.ConfigureArtifactFetcher(NewArtifactDownloader(ArtifactDownloadOptions{Client: server.Client(), AllowHTTP: true}))
	gateway.SetProfileResolver(func(ctx context.Context, cfg config.DatabaseConfig) (config.JDBCDriverProfile, error) {
		_, profile, err := catalog.GetProfile(cfg.DBType, "")
		if err != nil {
			return config.JDBCDriverProfile{}, err
		}
		profile.InstallPath = filepath.Join(paths.DriversDir, cfg.DBType, profile.Version)
		return *profile, nil
	})
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	for _, kind := range []string{"duckdb", "sqlite"} {
		t.Run(kind, func(t *testing.T) {
			driver, profile, err := catalog.GetRecommendedProfile(kind)
			if err != nil {
				t.Fatal(err)
			}
			for i, jar := range profile.Jars {
				mux.HandleFunc("/"+jar.Name, func(w http.ResponseWriter, r *http.Request) {
					http.ServeFile(w, r, filepath.Join(jars, jar.Name))
				})
				profile.Jars[i].URL = server.URL + "/" + jar.Name
			}
			if _, err := installer.InstallProfile(ctx, *driver, *profile); err != nil {
				t.Fatal(err)
			}
			if err := ds.ConnectDatabase(kind, "", 0, "", "", kind, ":memory:"); err != nil {
				t.Fatal(err)
			}
			if _, err := ds.ExecuteQuery(kind, "SELECT 1"); err != nil {
				t.Fatal(err)
			}
			if err := ds.CloseDatabase(kind); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "订单 test."+kind)
			connect := func() {
				if err := ds.ConnectDatabase(kind, "", 0, "", "", kind, "jdbc:"+kind+":"+path); err != nil {
					t.Fatal(err)
				}
			}
			query := func(sql string) *QueryResult {
				res, err := ds.ExecuteQuery(kind, sql)
				if err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
				return res
			}
			connect()
			defer ds.CloseDatabase(kind)
			query("CREATE TABLE orders (id INTEGER PRIMARY KEY, title VARCHAR)")
			query("INSERT INTO orders VALUES (1,'old')")
			nulls := query("SELECT NULL, '', NULL").Rows
			if len(nulls) != 1 || len(nulls[0]) != 3 || nulls[0][0] != nil || nulls[0][1] != "" || nulls[0][2] != nil {
				t.Fatalf("NULL vs empty %v", nulls)
			}
			query("CREATE VIEW summary AS SELECT title FROM orders")
			dbs, err := ds.ListDatabases(kind)
			if err != nil || len(dbs) != 1 {
				t.Fatalf("databases %v, %v", dbs, err)
			}
			db, schema := dbs[0], ""
			if kind == "duckdb" {
				schema = "main"
				schemas, err := ds.ListSchemas(kind, db)
				if err != nil || !slices.Contains(schemas, schema) {
					t.Fatalf("schemas %v, %v", schemas, err)
				}
			}
			for name, types := range map[string][]string{"orders": {"TABLE", "BASE TABLE"}, "summary": {"VIEW"}} {
				objects, err := ds.ListObjects(kind, db, schema, types)
				if err != nil || len(objects) != 1 || objects[0] != name {
					t.Fatalf("%s objects %v, %v", name, objects, err)
				}
				ddl, err := ds.GetTableDDLInSchema(kind, db, schema, name)
				if err != nil || !strings.Contains(ddl.DDL, name) {
					t.Fatalf("DDL %v, %v", ddl, err)
				}
			}
			meta, err := ds.GetTableSchemaInSchema(kind, db, schema, "orders")
			if err != nil || len(meta.Columns) != 2 || !meta.Columns[0].IsPrimaryKey {
				t.Fatalf("columns %+v, %v", meta, err)
			}
			apply := func(rows string) (int, error) {
				payload, err := json.Marshal(map[string]any{"product": kind, "database": db, "schema": schema, "table": "orders", "columns": []string{"id", "title"}, "keys": []string{"id"}, "rows": json.RawMessage(rows)})
				if err != nil {
					t.Fatal(err)
				}
				return gateway.ApplyTableRows(kind, string(payload))
			}
			if _, err := apply(`[{"number":1,"values":["2","new"]},{"number":2,"values":["1","duplicate"]}]`); err == nil {
				t.Fatal("duplicate primary key should roll back the first insert")
			}
			if rows := query("SELECT * FROM orders").Rows; len(rows) != 1 {
				t.Fatalf("rollback left %v", rows)
			}
			if _, err := apply(`[{"number":1,"values":["1","overwritten"],"before":["1","stale"]}]`); err == nil {
				t.Fatal("stale comparison should be rejected")
			}
			if count, err := apply(`[{"number":1,"values":["1","新记录"],"before":["1","old"]},{"number":2,"values":["2",null]},{"number":3,"values":["3","O'Reilly"]}]`); err != nil || count != 3 {
				t.Fatalf("transfer count %d, err %v", count, err)
			}
			var indexes *QueryResult
			if kind == "duckdb" {
				query(`CREATE UNIQUE INDEX "ix_orders_title" ON "main"."orders" ("title")`)
				indexes = query(`SELECT index_name, is_unique, is_primary, 'ART', expressions, '', is_primary, schema_name
					FROM duckdb_indexes() WHERE database_name=current_database() AND schema_name='main'
					AND table_name='orders' ORDER BY index_name`)
			} else {
				query(`CREATE UNIQUE INDEX "main"."ix_orders_title" ON "orders" ("title" DESC)`)
				indexes = query(`SELECT il.name, il."unique", il.origin='pk', 'BTREE', COALESCE(ix.name,'(表达式)'),
					CASE ix."desc" WHEN 1 THEN 'D' ELSE 'A' END, il.origin!='c'
					FROM pragma_index_list('orders','main') il JOIN pragma_index_xinfo(il.name,'main') ix ON ix."key"=1
					ORDER BY il.name,ix.seqno`)
			}
			if len(indexes.Rows) != 1 || indexes.Rows[0][0] != "ix_orders_title" {
				t.Fatalf("unexpected index metadata %v", indexes.Rows)
			}
			query(`DROP INDEX "main"."ix_orders_title"`)
			query(`ALTER TABLE "main"."orders" ADD COLUMN "notes" VARCHAR`)
			query(`ALTER TABLE "main"."orders" RENAME COLUMN "notes" TO "details"`)
			query(`ALTER TABLE "main"."orders" DROP COLUMN "details"`)
			if err := ds.CloseDatabase(kind); err != nil {
				t.Fatal(err)
			}
			connect()
			rows := query(`SELECT "title" FROM "main"."orders" ORDER BY id LIMIT 10 OFFSET 0`).Rows
			if len(rows) != 3 || rows[0][0] != "新记录" || rows[1][0] != nil || rows[2][0] != "O'Reilly" {
				t.Fatalf("rows %v", rows)
			}
		})
	}
	t.Run("sqlite_to_duckdb", func(t *testing.T) {
		for _, kind := range []string{"sqlite", "duckdb"} {
			path := filepath.Join(root, "订单 test."+kind)
			if err := ds.ConnectDatabase(kind, "", 0, "", "", kind, "jdbc:"+kind+":"+path); err != nil {
				t.Fatal(err)
			}
			defer ds.CloseDatabase(kind)
		}
		query := func(kind, sql string) *QueryResult {
			res, err := ds.ExecuteQuery(kind, sql)
			if err != nil {
				t.Fatalf("%s %s: %v", kind, sql, err)
			}
			return res
		}
		query("sqlite", "UPDATE orders SET title='同步成功' WHERE id=2")
		query("sqlite", "INSERT INTO orders VALUES (4, 'O''Neil')")
		source := query("sqlite", "SELECT id,title FROM orders WHERE id IN (2,4) ORDER BY id")
		before := query("duckdb", "SELECT id,title FROM orders WHERE id=2")
		payload, err := json.Marshal(map[string]any{
			"product": "duckdb", "database": "main", "schema": "main", "table": "orders",
			"columns": source.Columns, "keys": []string{"id"},
			"rows": []any{map[string]any{"number": 1, "values": source.Rows[0], "before": before.Rows[0]},
				map[string]any{"number": 2, "values": source.Rows[1]}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if n, err := gateway.ApplyTableRows("duckdb", string(payload)); err != nil || n != 2 {
			t.Fatalf("cross-db write %d, %v", n, err)
		}
		rows := query("duckdb", "SELECT title FROM orders ORDER BY id").Rows
		if len(rows) != 4 || rows[1][0] != "同步成功" || rows[2][0] != "O'Reilly" || rows[3][0] != "O'Neil" {
			t.Fatalf("unexpected destination %v", rows)
		}
	})
}

func TestH2BuiltinProfile(t *testing.T) {
	jars := os.Getenv("H2_JARS")
	if jars == "" {
		t.Skip("set H2_JARS to the folder with the built-in H2 jar")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	manager := NewAgentProcessManager(nil, AgentProcessConfig{JavaPath: java, AgentJar: os.Getenv("JDBC_AGENT_JAR")})
	handle, err := manager.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Stop()
	client, closeClient, err := NewGRPCJdbcAgentClient(ctx, "127.0.0.1", handle.Port)
	if err != nil {
		t.Fatal(err)
	}
	defer closeClient()
	gateway := NewManagedJDBCGateway(&managedGatewaySupervisor{current: &JDBCAgentConnection{Client: client, Token: handle.Token}})
	root := t.TempDir()
	catalog := NewDriverCatalogService(filepath.Join(root, "manifest.json"), root)
	_, profile, err := catalog.GetRecommendedProfile("h2")
	if err != nil {
		t.Fatal(err)
	}
	profile.InstallPath = root
	if err := os.Symlink(jars, filepath.Join(root, "jars")); err != nil {
		t.Fatal(err)
	}
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) { return *profile, nil })
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	targets := []string{"mem:test", "file:" + filepath.Join(root, "订单 test")}
	if os.Getenv("H2_TEST_TCP") == "1" {
		targets = append(targets, "testdb")
	}
	for _, target := range targets {
		connect := func() {
			if err := ds.ConnectDatabase("h2", "127.0.0.1", 19092, "sa", "", "h2", target); err != nil {
				t.Fatal(err)
			}
		}
		connect()
		dbs, err := ds.ListDatabases("h2")
		if err != nil || len(dbs) != 1 {
			t.Fatalf("catalog %v %v", dbs, err)
		}
		names, err := ds.ListSchemas("h2", dbs[0])
		if err != nil || !slices.Contains(names, "PUBLIC") {
			t.Fatalf("schemas %v %v", names, err)
		}
		if _, err := ds.ExecuteQuery("h2", "CREATE SCHEMA AUDIT"); err != nil {
			t.Fatal(err)
		}
		id, err := ds.OpenQuerySession("h2", dbs[0], "AUDIT")
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{"CREATE TABLE TEST (ID INT PRIMARY KEY, TITLE VARCHAR(50))", "INSERT INTO TEST VALUES (1,'ok')", "UPDATE TEST SET TITLE='done' WHERE ID=1"} {
			if _, err := ds.ExecuteQuery(id, q); err != nil {
				t.Fatal(err)
			}
		}
		if err := ds.CloseDatabase(id); err != nil {
			t.Fatal(err)
		}
		tables, err := ds.ListTablesInSchema("h2", dbs[0], "AUDIT")
		if err != nil || !slices.Contains(tables, "TEST") {
			t.Fatalf("tables %v %v", tables, err)
		}
		schema, err := ds.GetTableSchemaInSchema("h2", dbs[0], "AUDIT", "TEST")
		if err != nil || len(schema.Columns) != 2 || !schema.Columns[0].IsPrimaryKey {
			t.Fatalf("columns %v %v", schema, err)
		}
		if strings.HasPrefix(target, "file:") {
			if err := ds.CloseDatabase("h2"); err != nil {
				t.Fatal(err)
			}
			connect()
		}
		result, err := ds.ExecuteQuery("h2", "SELECT TITLE FROM AUDIT.TEST")
		if err != nil || len(result.Rows) != 1 || result.Rows[0][0] != "done" {
			t.Fatalf("read %v %v", result, err)
		}
		if err := ds.CloseDatabase("h2"); err != nil {
			t.Fatal(err)
		}
	}
}
