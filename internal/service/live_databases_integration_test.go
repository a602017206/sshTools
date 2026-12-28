//go:build integration

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"AHaSSHTools/internal/config"
	"github.com/google/uuid"
)

func openLiveSQL(t *testing.T, kind, version, database, user, password string) *DatabaseService {
	t.Helper()
	port := workbenchTestPort(t, "QA_"+strings.ToUpper(kind)+"_PORT")
	root := os.Getenv("QA_JDBC_ROOT")
	if !filepath.IsAbs(root) || password == "" {
		t.Fatal("请指定测试驱动目录和实例口令")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Fatal(err)
	}
	// t.Context 在清理前取消，代理需一直存活至测试模式删除完毕。
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	manager := NewAgentProcessManager(nil, AgentProcessConfig{JavaPath: java, AgentJar: os.Getenv("JDBC_AGENT_JAR")})
	handle, err := manager.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.Stop() })
	client, closeClient, err := NewGRPCJdbcAgentClient(ctx, "127.0.0.1", handle.Port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeClient() })
	gateway := NewManagedJDBCGateway(&managedGatewaySupervisor{current: &JDBCAgentConnection{Client: client, Token: handle.Token}})
	tmp := t.TempDir()
	catalog := NewDriverCatalogService(filepath.Join(tmp, "manifest.json"), tmp)
	_, profile, err := catalog.GetProfile(kind, version)
	if err != nil {
		t.Fatal(err)
	}
	profile.InstallPath = filepath.Join(root, kind, version)
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) { return *profile, nil })
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	if err := ds.ConnectDatabase("qa", "127.0.0.1", port, user, password, kind, database); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ds.CloseDatabase("qa") })
	return ds
}

func TestDatabaseInstancesSchemas(t *testing.T) {
	for _, db := range []struct{ kind, version, database, user, secret string }{
		{"postgresql", "42.7.7", "postgres", "postgres", "QA_DB_SECRET"},
		{"kingbase", "8.6.1", "test", "system", "QA_KB_SECRET"},
		{"opengauss", "6.0.0", "postgres", "qatester", "QA_OG_SECRET"},
	} {
		t.Run(db.kind, func(t *testing.T) {
			ds := openLiveSQL(t, db.kind, db.version, db.database, db.user, os.Getenv(db.secret))
			sql := func(id, statement string) *QueryResult {
				t.Helper()
				res, e := ds.ExecuteQuery(id, statement)
				if e != nil {
					t.Fatalf("%s: %v", statement, e)
				}
				return res
			}
			scalar := func(id, query string) string {
				t.Helper()
				r := sql(id, query)
				if len(r.Rows) != 1 || len(r.Rows[0]) != 1 {
					t.Fatalf("预期单个值 %s: %v", query, r.Rows)
				}
				return fmt.Sprint(r.Rows[0][0])
			}
			t.Log(scalar("qa", "SELECT version()"))
			mainSchema := scalar("qa", "SELECT current_schema()")
			tag := "qa_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
			first, second := tag+"_a", tag+"_b"
			open := func(schema string) string {
				t.Helper()
				id, e := ds.OpenQuerySession("qa", db.database, schema)
				if e != nil {
					t.Fatal(e)
				}
				t.Cleanup(func() { ds.CloseDatabase(id) })
				return id
			}
			for _, schema := range []string{first, second} {
				sql("qa", "CREATE SCHEMA "+schema)
				t.Cleanup(func() {
					if _, err := ds.ExecuteQuery("qa", "DROP SCHEMA "+schema+" CASCADE"); err != nil {
						t.Error(err)
					}
				})
				sql("qa", "CREATE TABLE "+schema+".k_marketplace_approval(id BIGINT PRIMARY KEY, note VARCHAR(64))")
			}
			// 故意让模式名匹配另一个模式在 JDBC 中的 LIKE 模式。
			shadow := tag + "xa"
			sql("qa", "CREATE SCHEMA "+shadow)
			t.Cleanup(func() {
				if _, e := ds.ExecuteQuery("qa", "DROP SCHEMA "+shadow+" CASCADE"); e != nil {
					t.Error(e)
				}
			})
			sql("qa", "CREATE TABLE "+shadow+".sibling_only(id INT)")
			a, b := open(first), open(second)
			// 在当前库和另一个库中使用相同对象名，但仅在另一库创建额外模式和字段。
			other := tag + "_db"
			sql("qa", "CREATE DATABASE "+other)
			t.Cleanup(func() {
				if _, e := ds.ExecuteQuery("qa", "DROP DATABASE "+other); e != nil {
					t.Error(e)
				}
			})
			otherID, e := ds.OpenQuerySession("qa", other, "public")
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { ds.CloseDatabase(otherID) })
			sql(otherID, "CREATE SCHEMA "+tag)
			sql(otherID, "CREATE SCHEMA "+first)
			sql(otherID, "CREATE TABLE "+first+".k_marketplace_approval(remote_id INTEGER PRIMARY KEY)")
			otherSchemas, e := ds.ListSchemas("qa", other)
			if e != nil || !slices.Contains(otherSchemas, tag) {
				t.Errorf("未读到跨库模式 %v", e)
			}
			otherMeta, e := ds.GetTableSchemaInSchema("qa", other, first, "k_marketplace_approval")
			if e != nil || otherMeta == nil || len(otherMeta.Columns) != 1 || otherMeta.Columns[0].Name != "remote_id" {
				t.Errorf("跨库字段不匹配 %v %+v", e, otherMeta)
			}
			if db.kind == "postgresql" {
				sql(otherID, "CREATE FUNCTION "+tag+".only_remote() RETURNS integer AS 'SELECT 1' LANGUAGE SQL")
				routines, e := ds.ListRoutines("qa", other, tag, true)
				if e != nil || !slices.Contains(routines, "only_remote") {
					t.Errorf("跨库函数 %v %v", routines, e)
				}
			}
			if _, e := ds.OpenQuerySession("qa", db.database, tag+"_missing"); e == nil {
				t.Error("错误模式被接受")
			}
			const table = "k_marketplace_approval"
			alter := "ALTER TABLE " + table + " ADD COLUMN IF NOT EXISTS "
			if db.kind == "opengauss" {
				// 6.0 Lite 不支持这个子句。验证原错误有方言提示，且没有悄悄重试写入。
				_, err := ds.ExecuteQuery(a, alter+"approval_type VARCHAR(16)")
				if err == nil || !strings.Contains(err.Error(), "IF NOT EXISTS") || !strings.Contains(err.Error(), "字段") {
					t.Errorf("缺少 openGauss 方言提示 %v", err)
				}
				alter = "ALTER TABLE " + table + " ADD COLUMN "
			}
			for _, field := range []string{"approval_type VARCHAR(16) NOT NULL DEFAULT 'PUBLISH'", "subscription_library_id BIGINT", "subscriber_team_id VARCHAR(32)", "scope_audience VARCHAR(4000)"} {
				sql(a, alter+field)
			}
			if db.kind != "opengauss" {
				sql(a, alter+"approval_type VARCHAR(16)")
			}
			sql(a, "COMMENT ON COLUMN "+table+".note IS '测试说明'")
			sql(a, "INSERT INTO "+table+"(id,note) VALUES(1,'数据')")
			sql(b, "INSERT INTO "+table+"(id,note) VALUES(1,'对照')")
			if n := sql(a, "UPDATE "+table+" SET approval_type='PUBLISH' WHERE approval_type IS NULL").Affected; n != 0 {
				t.Errorf("未匹配时影响 %d 行", n)
			}
			sql(a, "BEGIN")
			if n := sql(a, "UPDATE "+table+" SET note='变更' WHERE id=1").Affected; n != 1 {
				t.Errorf("更新影响 %d 行", n)
			}
			sql(a, "ROLLBACK")
			if scalar(a, "SELECT note FROM "+table) != "数据" || scalar(b, "SELECT note FROM "+table) != "对照" || scalar(a, "SELECT approval_type FROM "+table) != "PUBLISH" || scalar("qa", "SELECT current_schema()") != mainSchema {
				t.Fatal("模式、默认值或回滚异常")
			}
			databases, err := ds.ListDatabases("qa")
			if err != nil || !slices.Contains(databases, db.database) {
				t.Errorf("库列表 %v %v", databases, err)
			}
			schemas, err := ds.ListSchemas("qa", db.database)
			if err != nil || !slices.Contains(schemas, first) {
				t.Errorf("模式列表 %v %v", schemas, err)
			}
			for schema, want := range map[string]int{first: 6, second: 2} {
				names, err := ds.ListTablesInSchema("qa", db.database, schema)
				if err != nil || !slices.Contains(names, table) || slices.Contains(names, "sibling_only") {
					t.Errorf("%s 表列表 %v %v", schema, names, err)
				}
				meta, err := ds.GetTableSchemaInSchema("qa", db.database, schema, table)
				if err != nil || meta == nil || len(meta.Columns) != want || !meta.Columns[0].IsPrimaryKey || schema == first && meta.Columns[1].Description != "测试说明" {
					t.Errorf("%s 字段 %v %+v", schema, err, meta)
				}
			}
		})
	}
}

func TestDatabaseInstancesMongo(t *testing.T) {
	port := workbenchTestPort(t, "QA_MONGODB_PORT")
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	kind := NativeDatabaseTypeMongoDB
	svc := NewNativeDatabaseService(map[NativeDatabaseType]NativeDatabaseProvider{kind: NewDefaultMongoNativeProvider()})
	cfg := NativeDatabaseConfig{Type: kind, Host: "127.0.0.1", Port: port, User: "qa", Password: os.Getenv("QA_DB_SECRET"), Database: "admin", Timeout: 5 * time.Second}
	if err := svc.TestConnection(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := svc.Connect(ctx, "qa", cfg); err != nil {
		t.Fatal(err)
	}
	defer svc.CloseAll()
	name := "rows_" + uuid.NewString()
	const db = "workbench_qa"
	mutate := func(op, original, document string) error {
		p, _ := json.Marshal(map[string]string{"original": original, "document": document})
		_, e := svc.MutateResource(ctx, "qa", db, name, op, string(p))
		return e
	}
	query := func(filter string, skip int) mongoPage {
		t.Helper()
		p, _ := json.Marshal(map[string]any{"filter": filter, "sort": `{"rank":1}`, "skip": skip, "limit": 1})
		r, e := svc.ExecuteQuery(ctx, "qa", db, name, string(p))
		if e != nil {
			t.Fatal(e)
		}
		var page mongoPage
		if e = json.Unmarshal([]byte(r.Content), &page); e != nil {
			t.Fatal(e)
		}
		return page
	}
	const one = `{"_id":{"$oid":"507f1f77bcf86cd799439011"},"rank":1,"note":"测试","key":{"$numberLong":"9007199254740993"},"amount":{"$numberDecimal":"1.2300"},"ts":{"$date":"2026-12-26T12:00:00Z"}}`
	for _, doc := range []string{one, `{"rank":2,"note":"另一个"}`} {
		if e := mutate("insert", "", doc); e != nil {
			t.Fatal(e)
		}
	}
	if mutate("insert", "", one) == nil {
		t.Fatal("重复主键被接受")
	}
	dbs, e := svc.ListPrimaryResources(ctx, "qa")
	if e != nil || !slices.ContainsFunc(dbs, func(x NativeResource) bool { return x.Name == db }) {
		t.Fatalf("数据库列表 %v %v", dbs, e)
	}
	cols, e := svc.ListSecondaryResources(ctx, "qa", db)
	if e != nil || !slices.ContainsFunc(cols, func(x NativeResource) bool { return x.Name == name }) {
		t.Fatalf("集合列表 %v %v", cols, e)
	}
	p1, p2 := query("{}", 0), query("{}", 1)
	if !p1.HasMore || p2.HasMore || len(p1.Documents) != 1 || len(p2.Documents) != 1 || !strings.Contains(p2.Documents[0], "另一个") {
		t.Fatal(p1, p2)
	}
	old := p1.Documents[0]
	for _, v := range []string{"9007199254740993", "1.2300", "$date", "$oid"} {
		if !strings.Contains(old, v) {
			t.Fatalf("丢失类型或精度 %s", v)
		}
	}
	if e := mutate("replace", old, strings.Replace(old, "测试", "已修改", 1)); e != nil {
		t.Fatal(e)
	}
	if mutate("delete", old, "") == nil || mutate("replace", old, old) == nil {
		t.Fatal("允许旧快照覆盖新文档")
	}
	next := query(`{"note":"已修改"}`, 0)
	if len(next.Documents) != 1 || !strings.Contains(next.Documents[0], "9007199254740993") {
		t.Fatal(next)
	}
	for _, doc := range []string{next.Documents[0], p2.Documents[0]} {
		if e := mutate("delete", doc, ""); e != nil {
			t.Fatal(e)
		}
	}
	if len(query("{}", 0).Documents) != 0 {
		t.Fatal("文档仍存在")
	}
	// 相同数值改变 BSON 类型也属于并发修改。
	if e := mutate("insert", "", `{"_id":"numeric","item":{"qty":{"$numberInt":"3"}}}`); e != nil {
		t.Fatal(e)
	}
	before := query("{}", 0).Documents[0]
	after := strings.Replace(before, "$numberInt", "$numberLong", 1)
	if e := mutate("replace", before, after); e != nil {
		t.Fatal(e)
	}
	if r := query("{}", 0).Documents[0]; !strings.Contains(r, "$numberLong") {
		t.Fatal(r)
	}
	if e := mutate("replace", before, before); e == nil {
		t.Error("旧版本覆盖了类型变化")
	}
	if e := mutate("delete", before, ""); e == nil {
		t.Fatal("旧快照删除了数值相同但 BSON 类型不同的文档")
	}
	if e := mutate("delete", after, ""); e != nil {
		t.Fatal(e)
	}
	if e := mutate("insert", "", `{"_id":"array","nested":[{"a.b":{"$numberLong":"5"}}]}`); e != nil {
		t.Fatal(e)
	}
	before = query("{}", 0).Documents[0]
	after = strings.Replace(before, `"$numberLong": "5"`, `"$numberDouble": "5.0"`, 1)
	if before == after {
		t.Fatal(before)
	}
	if e := mutate("replace", before, after); e != nil {
		t.Fatal(e)
	}
	if e := mutate("delete", before, ""); e == nil {
		t.Fatal("数组内的类型变化未被识别")
	}
	if e := mutate("delete", after, ""); e != nil {
		t.Fatal(e)
	}
}
