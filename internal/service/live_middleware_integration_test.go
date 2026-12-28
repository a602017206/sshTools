//go:build integration

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

type liveSession struct {
	t       *testing.T
	ctx     context.Context
	svc     *NativeDatabaseService
	project string
}

func openLive(t *testing.T, kind NativeDatabaseType, port int, provider NativeDatabaseProvider) *liveSession {
	t.Helper()
	project := os.Getenv("QA_MIDDLEWARE")
	if project == "" {
		t.Skip("请运行 scripts/test-live-middleware.sh")
	}
	if !regexp.MustCompile("^ahaqa[a-z0-9]{6,24}$").MatchString(project) {
		t.Fatal("无效的临时项目名称")
	}
	svc := NewNativeDatabaseService(map[NativeDatabaseType]NativeDatabaseProvider{kind: provider})
	cfg := NativeDatabaseConfig{Type: kind, Host: "127.0.0.1", Port: port, Timeout: 5 * time.Second}
	if kind == NativeDatabaseTypeRabbitMQ {
		cfg.User = "workbench"
		cfg.Password = os.Getenv("QA_RABBIT_PASSWORD")
	}
	if kind == NativeDatabaseTypeKafka && port == 19093 {
		cfg.User = "workbench"
		cfg.Password = os.Getenv("QA_KAFKA_PASSWORD")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	t.Cleanup(cancel)
	t.Cleanup(func() {
		if e := svc.CloseAll(); e != nil {
			t.Error(e)
		}
	})
	if err := svc.TestConnection(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := svc.Connect(ctx, "qa", cfg); err != nil {
		t.Fatal(err)
	}
	return &liveSession{t, ctx, svc, project}
}

func (s *liveSession) resource(name string) NativeResourceDetails {
	s.t.Helper()
	list, err := s.svc.ListPrimaryResources(s.ctx, "qa")
	if err != nil {
		s.t.Fatal(err)
	}
	for _, v := range list {
		if v.Name == name {
			d, e := s.svc.DescribeResource(s.ctx, "qa", "", name)
			if e != nil || d.Name != name || !json.Valid([]byte(d.Content)) {
				s.t.Fatalf("读取 %s 详情失败 %v", name, e)
			}
			return d
		}
	}
	s.t.Fatalf("列表缺少 %s", name)
	return NativeResourceDetails{}
}
func (s *liveSession) query(parent, name, query string) string {
	s.t.Helper()
	r, e := s.svc.ExecuteQuery(s.ctx, "qa", parent, name, query)
	if e != nil {
		s.t.Fatalf("查询 %s %s %s: %v", parent, name, query, e)
	}
	if !json.Valid([]byte(r.Content)) {
		s.t.Fatalf("返回无效 JSON %q", r.Content)
	}
	return r.Content
}
func (s *liveSession) write(parent, name, op, payload string) string {
	s.t.Helper()
	r, e := s.svc.MutateResource(s.ctx, "qa", parent, name, op, payload)
	if e != nil {
		s.t.Fatalf("%s %s: %v", op, name, e)
	}
	return r.Content
}
func (s *liveSession) read(name, q string, count int) []messageRecord {
	s.t.Helper()
	var batch struct{ Messages []messageRecord }
	data := s.query("messages", name, q)
	if json.Unmarshal([]byte(data), &batch) != nil || len(batch.Messages) != count {
		s.t.Fatalf("希望 %d 条，收到 %s", count, data)
	}
	return batch.Messages
}

func TestLiveKafka(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeKafka, 19092, NewDefaultKafkaNativeProvider())
	name := s.project
	detail := s.resource(name)
	var meta struct {
		Partitions []struct {
			ID int `json:"id"`
		} `json:"partitions"`
	}
	if json.Unmarshal([]byte(detail.Content), &meta) != nil || len(meta.Partitions) != 2 ||
		meta.Partitions[0].ID != 0 || meta.Partitions[1].ID != 1 || strings.Count(detail.Content, `"leader"`) != 2 {
		t.Fatal(detail.Content)
	}
	for i := 0; i < 3; i++ {
		s.write("messages", name, "send_message", fmt.Sprintf(`{"partition":1,"key":"key%d","value":"中文%d","headers":{"trace":"test"}}`, i, i))
	}
	s.write("messages", name, "send_message", `{"partition":0,"value":"另一个分区"}`)
	first := s.read(name, `{"partition":1,"start":"earliest","limit":2}`, 2)
	if first[0].Value != "中文0" || first[0].Key != "key0" || first[0].Headers == nil || first[1].Value != "中文1" {
		t.Fatal(first)
	}
	last := s.read(name, `{"partition":1,"start":"latest","limit":1}`, 1)
	if last[0].Value != "中文2" || last[0].Offset == first[0].Offset {
		t.Fatal(last)
	}
	again := s.read(name, fmt.Sprintf(`{"partition":1,"start":"offset","offset":"%s","limit":1}`, first[1].Offset), 1)
	if again[0].Value != "中文1" {
		t.Fatal(again)
	}
	other := s.read(name, `{"partition":0,"start":"latest","limit":10}`, 1)
	if other[0].Value != "另一个分区" {
		t.Fatal(other)
	}
	long := strings.Repeat("汉", maxPreviewBytes/3+2)
	s.write("messages", name, "send_message", fmt.Sprintf(`{"partition":0,"value":"%s"}`, long))
	checkTextPreview(t, s.read(name, `{"partition":0,"start":"latest","limit":1}`, 1)[0], long)
}

func checkTextPreview(t *testing.T, m messageRecord, body string) {
	t.Helper()
	if m.Binary || !m.Truncated || m.Value != strings.Repeat("汉", maxPreviewBytes/3) || m.Bytes != len(body) {
		t.Errorf("中文长消息预览异常 binary=%v bytes=%d preview=%d", m.Binary, m.Bytes, len(m.Value))
	}
}

func TestLiveKafkaSCRAM(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeKafka, 19093, NewDefaultKafkaNativeProvider())
	if !strings.Contains(s.resource(s.project).Content, `"partitions"`) {
		t.Fatal("未读取认证端口的主题分区")
	}
}

func TestLiveRabbitMQ(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeRabbitMQ, 15673, NewDefaultRabbitMQNativeProvider())
	name := s.project + "-" + uuid.NewString()
	// 使用独立 AMQP 通道建立空队列，收发和监控走应用入口。
	conn, e := amqp.Dial("amqp://workbench:" + os.Getenv("QA_RABBIT_PASSWORD") + "@127.0.0.1:15673/")
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	ch, e := conn.Channel()
	if e != nil {
		t.Fatal(e)
	}
	defer ch.Close()
	if _, e = ch.QueueDeclare(name, true, false, false, false, nil); e != nil {
		t.Fatal(e)
	}
	defer ch.QueueDelete(name, false, false, false)
	s.resource(name)
	d, e := s.svc.DescribeSession(s.ctx, "qa")
	if e != nil || !strings.Contains(d.Content, name) {
		t.Fatalf("队列监控 %v %s", e, d.Content)
	}
	for i := 1; i <= 2; i++ {
		s.write("messages", name, "send_message", fmt.Sprintf(`{"value":"消息%d","key":"id%d","headers":{"trace":"qa"}}`, i, i))
	}
	for i := 0; i < 2; i++ {
		msgs := s.read(name, `{"limit":5,"requeue":true}`, 2)
		if msgs[0].ID == msgs[1].ID || msgs[0].Headers == nil || msgs[0].Redelivered != (i == 1) || !strings.HasPrefix(msgs[0].Value, "消息") {
			t.Fatal(msgs)
		}
	}
	long := strings.Repeat("汉", maxPreviewBytes/3+2)
	s.write("messages", name, "send_message", fmt.Sprintf(`{"value":"%s","key":"long"}`, long))
	msgs := s.read(name, `{"limit":5,"requeue":true}`, 3)
	found := false
	for _, m := range msgs {
		if m.ID == "long" {
			found = true
			checkTextPreview(t, m, long)
		}
	}
	if !found {
		t.Fatal("未找到长消息")
	}
	if _, e = s.svc.MutateResource(s.ctx, "qa", "messages", name+"-absent", "send_message", `{"value":"无法投递"}`); e == nil || !strings.Contains(e.Error(), "未路由") {
		t.Fatalf("不存在的队列 %v", e)
	}
}

func TestLiveElasticsearch(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeElasticsearch, 19200, NewDefaultElasticsearchNativeProvider())
	name := "qa-" + uuid.NewString()
	s.write("", name, "create_index", `{"settings":{"number_of_replicas":0}}`)
	defer s.write("", name, "delete_index", "{}")
	s.resource(name)
	if _, e := s.svc.DescribeSession(s.ctx, "qa"); e != nil {
		t.Fatal(e)
	}
	s.write("", name, "index_document", `{"id":"doc1","document":{"code":"old","keep":"保留"}}`)
	s.write("", name, "update_document", `{"id":"doc1","document":{"code":"new"}}`)
	s.write("", name, "refresh_index", "{}")
	res := s.query("", name, `{"query":{"match":{"code":"new"}}}`)
	if !strings.Contains(res, "保留") || !strings.Contains(res, "doc1") {
		t.Fatal(res)
	}
	if r := s.query("", "", `{"method":"GET","path":"/_cat/indices?format=json&h=index"}`); !strings.Contains(r, name) || !strings.Contains(r, `"body":[`) {
		t.Fatal(r)
	}
	if r := s.query("analyze", name, `{"text":"Hello QA","analyzer":"standard"}`); !strings.Contains(r, "hello") {
		t.Fatal(r)
	}
	if r := s.query("shards", name, "{}"); !strings.Contains(r, name) {
		t.Fatal(r)
	}
	s.write("", name, "delete_document", `{"id":"doc1"}`)
	s.write("", name, "refresh_index", "{}")
	if r := s.query("", name, `{"query":{"match_all":{}}}`); strings.Contains(r, "doc1") {
		t.Fatal(r)
	}
}

func TestLiveRedis(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeRedis, 16379, NewDefaultRedisNativeProvider())
	prefix := "qa:" + uuid.NewString() + ":"
	const db = "3"
	key := prefix + "string"
	s.write(db, key, "set", `{"value":"中文\n行","ttlSeconds":120}`)
	defer s.write(db, key, "delete", "{}")
	if r := s.query(db, "", "GET "+key); !strings.Contains(r, `"result":"中文\n行"`) {
		t.Fatal(r)
	}
	if r := s.query("0", "", "GET "+key); !strings.Contains(r, `"result":null`) {
		t.Fatal(r)
	}
	s.write(db, key, "save", `{"existing":true,"type":"string","value":"{\"n\":123}","keepTTL":true}`)
	var ttl struct{ Result int }
	if json.Unmarshal([]byte(s.query(db, "", "TTL "+key)), &ttl) != nil || ttl.Result <= 0 {
		t.Fatal("TTL 丢失")
	}
	page, e := s.svc.ListSecondaryResourcesPage(s.ctx, "qa", db, prefix+"*", "", 100)
	if e != nil || len(page.Items) != 1 || page.Items[0].Name != key || page.Items[0].KeyType != "string" {
		t.Fatalf("扫描 %v %+v", e, page)
	}
	if _, e = s.svc.ExecuteQuery(s.ctx, "qa", db, "", fmt.Sprintf(`{"mode":"cli","command":"DEL %s","readOnly":true}`, key)); e == nil {
		t.Fatal("只读模式接受了写入")
	}
	for kind, initial := range map[string]string{
		"hash": `{"type":"hash","fields":{"x":"first","y":"second"}}`,
		"list": `{"type":"list","items":["first","second"]}`,
		"set":  `{"type":"set","members":["first","second"]}`,
		"zset": `{"type":"zset","entries":[{"member":"first","score":1},{"member":"second","score":2}]}`,
	} {
		t.Run(kind, func(t *testing.T) {
			sub := *s
			sub.t = t
			k := prefix + kind
			sub.write(db, k, "create_key", initial)
			defer sub.write(db, k, "delete", "{}")
			get := func(cursor, search string) redisItemPage {
				t.Helper()
				query := fmt.Sprintf(`{"mode":"collection","type":"%s","count":1,"cursor":"%s","search":"%s"}`, kind, cursor, search)
				var p redisItemPage
				if err := json.Unmarshal([]byte(sub.query(db, k, query)), &p); err != nil || len(p.Items) != 1 {
					t.Fatalf("%s %+v %v", query, p, err)
				}
				return p
			}
			first := get("", "")
			if first.Next == "" || get(first.Next, "").Items[0].Value == first.Items[0].Value {
				t.Fatal("翻页重复")
			}
			sub.write(db, k, "collection_item", fmt.Sprintf(`{"type":"%s","action":"add","value":"新值","field":"z","score":"3"}`, kind))
			p := get("", "新值")
			if p.Total != 3 {
				t.Fatal(p)
			}
			modify := func(action string, item redisItem) string {
				data, _ := json.Marshal(item)
				return fmt.Sprintf(`{"type":"%s","action":"%s","original":%s,"value":"{\"id\":42}","field":"z","score":"4.5","length":3}`, kind, action, data)
			}
			edit := modify("edit", p.Items[0])
			sub.write(db, k, "collection_item", edit)
			if _, e := sub.svc.MutateResource(sub.ctx, "qa", db, k, "collection_item", edit); e == nil {
				t.Fatal("过期编辑未被拒绝")
			}
			row := get("", "42").Items[0]
			if row.Value != `{"id":42}` {
				t.Fatal(row)
			}
			sub.write(db, k, "collection_item", modify("delete", row))
			if get("", "").Total != 2 {
				t.Fatal("单项删除失败")
			}
		})
	}
}

func TestLiveRedisStream(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeRedis, 16379, NewDefaultRedisNativeProvider())
	k := "qa:" + uuid.NewString()
	change := func(data string) { t.Helper(); s.write("2", k, "stream", data) }
	change(`{"action":"create","id":"1-0","fields":[{"name":"body","value":"{\"n\":1}"}]}`)
	defer s.write("2", k, "delete", "{}")
	change(`{"action":"add","id":"2-0","fields":[{"name":"body","value":"中文"}]}`)
	if r := s.query("2", k, `{"mode":"stream","type":"messages","count":1,"search":"中文"}`); !strings.Contains(r, "2-0") {
		t.Fatal(r)
	}
	change(`{"action":"create_group","group":"qa","id":"0-0"}`)
	change(`{"action":"create_consumer","group":"qa","consumer":"target"}`)
	if r := s.query("2", k, `{"mode":"stream","type":"groups"}`); !strings.Contains(r, "qa") {
		t.Fatal(r)
	}
	s.query("2", k, "XREADGROUP GROUP qa source COUNT 1 STREAMS "+k+" >")
	pending := func() string { return s.query("2", k, `{"mode":"stream","type":"pending","count":5,"group":"qa"}`) }
	if r := pending(); !strings.Contains(r, "source") {
		t.Fatal(r)
	}
	if _, e := s.svc.MutateResource(s.ctx, "qa", "2", k, "stream", `{"action":"delete_consumer","group":"qa","consumer":"source"}`); e == nil {
		t.Fatal("仍有待确认消息时删除了消费者")
	}
	change(`{"action":"claim","group":"qa","consumer":"source","target":"target","id":"1-0"}`)
	if r := pending(); !strings.Contains(r, "target") {
		t.Fatal(r)
	}
	change(`{"action":"ack","group":"qa","consumer":"target","id":"1-0"}`)
	if r := pending(); !strings.Contains(r, `"items":[]`) {
		t.Fatal(r)
	}
	change(`{"action":"delete_consumer","group":"qa","consumer":"target"}`)
	change(`{"action":"destroy_group","group":"qa"}`)
	change(`{"action":"delete","id":"1-0"}`)
}

func TestLiveRedisCreateConflict(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeRedis, 16379, NewDefaultRedisNativeProvider())
	k := "qa:" + uuid.NewString()
	s.write("1", k, "create_key", `{"type":"string","value":"保留","ttlSeconds":90}`)
	defer s.write("1", k, "delete", "{}")
	for _, p := range []string{`{"type":"string","value":"覆盖"}`, `{"type":"list","items":["覆盖"]}`} {
		if _, err := s.svc.MutateResource(s.ctx, "qa", "1", k, "create_key", p); err == nil || !strings.Contains(err.Error(), "已存在") {
			t.Errorf("创建同名键应拒绝，得到 %v", err)
		}
	}
	if r := s.query("1", "", "GET "+k); !strings.Contains(r, "保留") {
		t.Fatal(r)
	}
	var ttl struct{ Result int }
	if json.Unmarshal([]byte(s.query("1", "", "TTL "+k)), &ttl) != nil || ttl.Result <= 0 {
		t.Error("同名创建破坏原 TTL")
	}
}

func TestLiveRedisConcurrentCreate(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeRedis, 16379, NewDefaultRedisNativeProvider())
	k := "qa:" + uuid.NewString()
	const n = 8
	type result struct {
		index int
		err   error
	}
	results := make(chan result, n)
	for i := 0; i < n; i++ {
		go func() {
			_, err := s.svc.MutateResource(s.ctx, "qa", "0", k, "create_key", fmt.Sprintf(`{"type":"list","items":["winner-%d"],"ttlSeconds":90}`, i))
			results <- result{i, err}
		}()
	}
	winner := -1
	for i := 0; i < n; i++ {
		r := <-results
		if r.err != nil {
			if !strings.Contains(r.err.Error(), "已存在") {
				t.Error(r.err)
			}
			continue
		}
		if winner != -1 {
			t.Error("并发重复创建成功")
		}
		winner = r.index
	}
	if winner < 0 {
		t.Fatal("没有创建成功")
	}
	defer s.write("0", k, "delete", "{}")
	var row struct{ Result []string }
	if err := json.Unmarshal([]byte(s.query("0", "", "LRANGE "+k+" 0 -1")), &row); err != nil || len(row.Result) != 1 || row.Result[0] != fmt.Sprintf("winner-%d", winner) {
		t.Fatalf("并发创建后内容异常 %+v", row)
	}
}

func TestLiveElasticsearchTemplate(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeElasticsearch, 19200, NewDefaultElasticsearchNativeProvider())
	// 模板的存储随一次性 ES 实例清理。
	name := "qa-" + uuid.NewString()
	body := fmt.Sprintf(`{"index_patterns":["%s-*"],"template":{"mappings":{"properties":{"ticket":{"type":"keyword"}}}}}`, name)
	if r := s.query("simulate_index_template", "", body); !strings.Contains(r, "ticket") {
		t.Fatal(r)
	}
	s.write("index_template", name, "create_template", body)
	if r := s.query("index_template", "", "{}"); !strings.Contains(r, name) {
		t.Fatal("列表缺少新建模板")
	}
	if r := s.query("index_template", name, "{}"); !strings.Contains(r, "ticket") {
		t.Fatal(r)
	}
	if _, err := s.svc.MutateResource(s.ctx, "qa", "index_template", name, "create_template", body); err == nil {
		t.Fatal("同名模板被覆盖")
	}
	s.write("index_template", name, "update_template", strings.Replace(body, "ticket", "ticket2", 1))
	if r := s.query("index_template", name, "{}"); !strings.Contains(r, "ticket2") {
		t.Fatal(r)
	}
}

func TestLiveRedisEmptyCollection(t *testing.T) {
	s := openLive(t, NativeDatabaseTypeRedis, 16379, NewDefaultRedisNativeProvider())
	k := "qa:" + uuid.NewString()
	for _, payload := range []string{`{"type":"zset","entries":[]}`, `{"type":"list","items":[]}`, `{"type":"hash","fields":{}}`, `{"type":"set","members":[]}`} {
		if _, e := s.svc.MutateResource(s.ctx, "qa", "0", k, "create_key", payload); e == nil {
			t.Errorf("%s 提示创建成功，实际查询结果 %s", payload, s.query("0", "", "EXISTS "+k))
		}
	}
}
