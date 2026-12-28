//go:build integration

package service

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"AHaSSHTools/internal/config"
	"github.com/google/uuid"
)

// 仅显式传入回环测试端口时运行。不能回退到用户保存的连接或默认服务端口。
func workbenchTestPort(t *testing.T, name string) int {
	t.Helper()
	raw := os.Getenv(name)
	if raw == "" {
		t.Skipf("未设置 %s，跳过本地服务联调", name)
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1024 || port > 65535 {
		t.Fatalf("无效的测试端口 %s", name)
	}
	return port
}

// TestWorkbenchMySQL 从没有默认库的连接打开查询页，所有表都只在该会话内存活。
func TestWorkbenchMySQL(t *testing.T) {
	port := workbenchTestPort(t, "QA_MYSQL_PORT")
	jars := os.Getenv("QA_MYSQL_JARS")
	if !filepath.IsAbs(jars) {
		t.Fatal("QA_MYSQL_JARS 应为 MySQL JDBC 驱动目录的绝对路径")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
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
	root := t.TempDir()
	catalog := NewDriverCatalogService(filepath.Join(root, "manifest.json"), root)
	_, profile, err := catalog.GetRecommendedProfile("mysql")
	if err != nil {
		t.Fatal(err)
	}
	profile.InstallPath = root
	if err := os.Symlink(jars, filepath.Join(root, "jars")); err != nil {
		t.Fatal(err)
	}
	gateway.SetProfileResolver(func(context.Context, config.DatabaseConfig) (config.JDBCDriverProfile, error) { return *profile, nil })
	ds := NewDatabaseServiceWithGateway(nil, gateway)
	if err := ds.ConnectDatabase("qa", "127.0.0.1", port, "workbench_qa", os.Getenv("QA_MYSQL_PASSWORD"), "mysql", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ds.CloseDatabase("qa") })
	open := func() string {
		t.Helper()
		id, err := ds.OpenQuerySession("qa", "workbench_qa", "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ds.CloseDatabase(id) })
		return id
	}
	query := func(id, sql string) *QueryResult {
		t.Helper()
		res, err := ds.ExecuteQuery(id, sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return res
	}
	id := open()
	for _, sql := range []string{
		"CREATE TEMPORARY TABLE qa_player (id BIGINT PRIMARY KEY, email VARCHAR(80))",
		"INSERT INTO qa_player VALUES (7, 'sample@example.invalid')",
		"SET @my_email = 'sample@example.invalid'",
		"SELECT id INTO @my_id FROM qa_player WHERE email = @my_email LIMIT 1",
		"CREATE TEMPORARY TABLE qa_invites (id INT PRIMARY KEY, player_id BIGINT NOT NULL)",
		"INSERT INTO qa_invites WITH RECURSIVE seq AS (SELECT 1 AS n UNION ALL SELECT n+1 FROM seq WHERE n < 100) SELECT n, @my_id FROM seq",
	} {
		query(id, sql)
	}
	if rows := query(id, "SELECT DATABASE(),COUNT(*),MIN(player_id) FROM qa_invites").Rows; len(rows) != 1 || len(rows[0]) != 3 || rows[0][0] != "workbench_qa" || rows[0][1] != "100" || rows[0][2] != "7" {
		t.Fatalf("查询结果不符合预期 %v", rows)
	}
	if rows := query(open(), "SELECT IFNULL(@my_id, 0)").Rows; len(rows) != 1 || len(rows[0]) != 1 || rows[0][0] != "0" {
		t.Fatalf("变量跨会话泄漏 %v", rows)
	}
	if rows := query("qa", "SELECT IFNULL(DATABASE(), 'unset')").Rows; len(rows) != 1 || len(rows[0]) != 1 || rows[0][0] != "unset" {
		t.Fatalf("主连接选库状态被改变 %v", rows)
	}
}

// TestWorkbenchCaches 只对随机生成的测试键执行读写，设置短期过期时间并在结束时清理。
func TestWorkbenchCaches(t *testing.T) {
	for _, kind := range []NativeDatabaseType{NativeDatabaseTypeMemcached, NativeDatabaseTypeValkey} {
		t.Run(string(kind), func(t *testing.T) {
			port := workbenchTestPort(t, "QA_"+strings.ToUpper(string(kind))+"_PORT")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			svc := NewNativeDatabaseService(map[NativeDatabaseType]NativeDatabaseProvider{
				NativeDatabaseTypeMemcached: NewDefaultMemcachedNativeProvider(), NativeDatabaseTypeValkey: NewDefaultRedisNativeProvider(),
			})
			cfg := NativeDatabaseConfig{Type: kind, Host: "127.0.0.1", Port: port, Timeout: 3 * time.Second}
			if err := svc.Connect(ctx, "qa", cfg); err != nil {
				t.Fatal(err)
			}
			defer svc.CloseAll()
			key := "qa:" + uuid.NewString()
			op, payload, command := "set", `{"value":"测试\n文本","ttlSeconds":60}`, "GET "+key
			if kind == NativeDatabaseTypeMemcached {
				op, payload, command = "add", `{"value":"测试\n文本","ttl":60}`, "gets"
			}
			if _, err := svc.MutateResource(ctx, "qa", "0", key, op, payload); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := svc.MutateResource(ctx, "qa", "0", key, "delete", ""); err != nil {
					t.Error(err)
				}
			}()
			result, err := svc.ExecuteQuery(ctx, "qa", "0", key, command)
			if err != nil || !strings.Contains(result.Content, `测试\n文本`) {
				t.Fatalf("读取失败 %v %s", err, result.Content)
			}
			if kind == NativeDatabaseTypeMemcached {
				var item cacheItem
				if err := json.Unmarshal([]byte(result.Content), &item); err != nil {
					t.Fatal(err)
				}
				item.Value = "新值"
				item.TTL = 60
				data, _ := json.Marshal(item)
				if _, err := svc.MutateResource(ctx, "qa", "0", key, "cas", string(data)); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.MutateResource(ctx, "qa", "0", key, "cas", string(data)); err == nil {
					t.Fatal("过期版本不应覆盖新值")
				}
			}
		})
	}
}
