package service

import (
	"context"
	"encoding/json"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/drivertest"
	"net/url"
	"strings"
	"testing"
)

func TestMongoAuthenticationSource(t *testing.T) {
	cfg := NativeDatabaseConfig{Host: "localhost", User: "db", Password: "a:/@b", Database: "users"}
	u, err := url.Parse(mongoNativeURI(cfg))
	if err != nil || u.Query().Get("authSource") != "users" {
		t.Fatal("authSource missing")
	}
	if pass, _ := u.User.Password(); pass != cfg.Password {
		t.Fatal("incorrect password encoding")
	}
	cfg.User = ""
	if strings.Contains(mongoNativeURI(cfg), "@") {
		t.Fatal("unexpected authentication")
	}
}

func TestMongoDocuments(t *testing.T) {
	ctx := context.Background()
	wire := drivertest.NewMockDeployment()
	opts := options.Client()
	opts.Deployment = wire
	client, err := mongo.Connect(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	s := &mongoNativeSession{client: &mongoGoClient{client: client}}
	id := bson.NewObjectID()
	doc := bson.D{{Key: "_id", Value: id}, {Key: "n", Value: int64(9007199254740993)}}
	wire.AddResponses(bson.D{{Key: "ok", Value: 1}, {Key: "cursor", Value: bson.D{
		{Key: "id", Value: int64(0)}, {Key: "ns", Value: "store.items"}, {Key: "firstBatch", Value: bson.A{doc, doc}},
	}}})
	res, err := s.ExecuteQuery(ctx, "store", "items", `{"filter":"{}","sort":"{}","limit":1}`)
	if err != nil {
		t.Fatal(err)
	}
	var page mongoPage
	if err := json.Unmarshal([]byte(res.Content), &page); err != nil || len(page.Documents) != 1 || !page.HasMore {
		t.Fatalf("page %s", res.Content)
	}
	original := page.Documents[0]
	if !strings.Contains(original, id.Hex()) || !strings.Contains(original, "9007199254740993") || !strings.Contains(original, "$numberLong") {
		t.Fatal(original)
	}
	mutate := func(op, document string) error {
		payload, _ := json.Marshal(map[string]string{"original": original, "document": document})
		_, err := s.MutateResource(ctx, "store", "items", op, string(payload))
		return err
	}
	if err := mutate("replace", `{"_id":42}`); err == nil || !strings.Contains(err.Error(), "_id") {
		t.Fatalf("id change %v", err)
	}
	for _, op := range []string{"insert", "replace", "delete"} {
		wire.AddResponses(bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: int32(1)}, {Key: "nModified", Value: int32(1)}})
		if err := mutate(op, original); err != nil {
			t.Fatalf("%s %v", op, err)
		}
	}
	wire.AddResponses(bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: int32(0)}})
	if err := mutate("delete", original); err == nil || !strings.Contains(err.Error(), "刷新") {
		t.Fatalf("missing conflict %v", err)
	}
}

func TestMongoInvalidRequests(t *testing.T) {
	s := &mongoNativeSession{}
	for _, q := range []string{`{"limit":101}`, `{"limit":1,"skip":-1}`, `{"limit":5,"filter":"[]"}`, `{"limit":3,"filter":"{}","sort":"no"}`} {
		if _, err := s.ExecuteQuery(context.Background(), "db", "test", q); err == nil || err == ErrNativeOperationUnsupported {
			t.Fatalf("query %s err=%v", q, err)
		}
	}
	if _, err := mongoDocument(`{"_id":1,"_id":2}`); err == nil {
		t.Fatal("duplicate _id")
	}
}

func TestMongoSnapshotChecksNestedNumericTypes(t *testing.T) {
	doc, err := mongoDocument(`{"value":3,"array":[{"ratio":{"$numberDouble":"2.0"}},{"a.b":{"$numberDecimal":"1.20"}}],"order":{"id":{"$numberLong":"123"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bson.MarshalExtJSON(mongoSnapshotExpr(doc), true, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"int"`, `"long"`, `"double"`, `"decimal"`, `"$arrayElemAt"`, `"$getField"`, `"$$ROOT.order.id"`} {
		if !strings.Contains(string(raw), part) {
			t.Fatalf("缺少类型条件 %s: %s", part, raw)
		}
	}
}
