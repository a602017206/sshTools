package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type mongoPage struct {
	Documents []string `json:"documents"`
	HasMore   bool     `json:"hasMore"`
}

func (s *mongoNativeSession) collection(database, name string) (*mongo.Collection, error) {
	if strings.TrimSpace(database) == "" || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("请选择 MongoDB 数据库和集合")
	}
	client, ok := s.client.(*mongoGoClient)
	if !ok {
		return nil, ErrNativeOperationUnsupported
	}
	return client.client.Database(database).Collection(name), nil
}

// 使用有序 BSON 解析筛选、排序和文档，保留组合排序及嵌套标识符的字段顺序。
func mongoDocument(text string) (bson.D, error) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "{") || !json.Valid([]byte(text)) {
		return nil, fmt.Errorf("请输入合法的 JSON 对象")
	}
	var doc bson.D
	if err := bson.UnmarshalExtJSON([]byte(text), false, &doc); err != nil {
		return nil, fmt.Errorf("扩展 JSON 无效: %w", err)
	}
	seen := map[string]bool{}
	for _, field := range doc {
		if seen[field.Key] {
			return nil, fmt.Errorf("字段重复: %s", field.Key)
		}
		seen[field.Key] = true
	}
	return doc, nil
}

func (s *mongoNativeSession) ExecuteQuery(ctx context.Context, database, name, query string) (NativeQueryResult, error) {
	var req struct {
		Filter string
		Sort   string
		Skip   int64
		Limit  int64
	}
	if err := json.Unmarshal([]byte(query), &req); err != nil || req.Skip < 0 || req.Limit < 1 || req.Limit > 100 {
		return NativeQueryResult{}, fmt.Errorf("MongoDB 分页参数无效，每页应为 1 到 100 条")
	}
	filter, err := mongoDocument(req.Filter)
	if err != nil {
		return NativeQueryResult{}, fmt.Errorf("筛选条件: %w", err)
	}
	sort, err := mongoDocument(req.Sort)
	if err != nil {
		return NativeQueryResult{}, fmt.Errorf("排序: %w", err)
	}
	if !slices.ContainsFunc(sort, func(field bson.E) bool { return field.Key == "_id" }) {
		sort = append(sort, bson.E{Key: "_id", Value: 1})
	}
	coll, err := s.collection(database, name)
	if err != nil {
		return NativeQueryResult{}, err
	}
	cur, err := coll.Find(ctx, filter, options.Find().SetSort(sort).SetSkip(req.Skip).SetLimit(req.Limit+1))
	if err != nil {
		return NativeQueryResult{}, err
	}
	defer cur.Close(ctx)
	page := mongoPage{Documents: []string{}}
	total := 0
	for cur.Next(ctx) {
		if int64(len(page.Documents)) == req.Limit {
			page.HasMore = true
			break
		}
		text, err := bson.MarshalExtJSONIndent(cur.Current, true, false, "", "  ")
		if err != nil {
			return NativeQueryResult{}, err
		}
		total += len(text)
		if total > 8<<20 {
			if len(page.Documents) == 0 {
				return NativeQueryResult{}, fmt.Errorf("单条文档展开后超过 8 MiB，请缩小查询范围")
			}
			page.HasMore = true
			break
		}
		page.Documents = append(page.Documents, string(text))
	}
	if err := cur.Err(); err != nil {
		return NativeQueryResult{}, err
	}
	content, err := json.Marshal(page)
	return NativeQueryResult{Content: string(content)}, err
}

func mongoID(doc bson.D) (bson.RawValue, error) {
	buf, err := bson.Marshal(doc)
	if err != nil {
		return bson.RawValue{}, err
	}
	id, err := bson.Raw(buf).LookupErr("_id")
	if err != nil {
		return bson.RawValue{}, fmt.Errorf("文档缺少 _id")
	}
	return id, nil
}

// MongoDB 的 $eq 将数值相等的 int、long、double 和 decimal 视为相等。
// 在同一个写入条件内比较数值类型，避免用旧快照覆盖或删除仅改变类型的文档。
func mongoSnapshotExpr(original bson.D) bson.M {
	sameValue := bson.M{"$eq": bson.A{"$$ROOT", bson.M{"$literal": original}}}
	var checks bson.A
	var visit func(any, any)
	visit = func(value, path any) {
		var kind string
		switch v := value.(type) {
		case bson.D:
			for _, field := range v {
				if base, ok := path.(string); ok && field.Key != "" && !strings.ContainsAny(field.Key, ".$") {
					visit(field.Value, base+"."+field.Key)
				} else {
					// 包含点号或美元符号的字段按字面量读取，不能解释为路径或表达式。
					visit(field.Value, bson.M{"$getField": bson.M{"input": path, "field": bson.M{"$literal": field.Key}}})
				}
			}
			return
		case bson.A:
			for i, item := range v {
				visit(item, bson.M{"$arrayElemAt": bson.A{path, i}})
			}
			return
		case int32:
			kind = "int"
		case int64:
			kind = "long"
		case float64:
			kind = "double"
		case bson.Decimal128:
			kind = "decimal"
		default:
			return
		}
		checks = append(checks, bson.M{"$eq": bson.A{bson.M{"$type": path}, kind}})
	}
	visit(original, "$$ROOT")
	if len(checks) == 0 {
		return sameValue
	}
	// 先确认结构和值相同，再读取数组下标，防止并发更改字段结构导致表达式报错。
	return bson.M{"$cond": bson.A{sameValue, bson.M{"$and": checks}, false}}
}

func (s *mongoNativeSession) MutateResource(ctx context.Context, database, name, operation, payload string) (NativeMutationResult, error) {
	var req struct{ Original, Document string }
	if err := json.Unmarshal([]byte(payload), &req); err != nil {
		return NativeMutationResult{}, fmt.Errorf("MongoDB 文档请求格式错误")
	}
	coll, err := s.collection(database, name)
	if err != nil {
		return NativeMutationResult{}, err
	}
	var document bson.D
	if operation == "insert" || operation == "replace" {
		document, err = mongoDocument(req.Document)
		if err != nil {
			return NativeMutationResult{}, err
		}
	}
	if operation == "insert" {
		if _, err := coll.InsertOne(ctx, document); err != nil {
			return NativeMutationResult{}, err
		}
		return NativeMutationResult{Summary: "已新增 1 条文档"}, nil
	}
	if operation != "replace" && operation != "delete" {
		return NativeMutationResult{}, ErrNativeOperationUnsupported
	}
	original, err := mongoDocument(req.Original)
	if err != nil {
		return NativeMutationResult{}, err
	}
	id, err := mongoID(original)
	if err != nil {
		return NativeMutationResult{}, err
	}
	// 精确匹配原始 _id，并拒绝覆盖打开编辑器后已变化的记录。
	filter := bson.D{
		{Key: "_id", Value: bson.D{{Key: "$eq", Value: id}}},
		{Key: "$expr", Value: mongoSnapshotExpr(original)},
	}
	if operation == "replace" {
		next, err := mongoID(document)
		if err != nil || !next.Equal(id) {
			return NativeMutationResult{}, fmt.Errorf("不能删除或修改 _id")
		}
		result, err := coll.ReplaceOne(ctx, filter, document)
		if err != nil {
			return NativeMutationResult{}, err
		}
		if result.MatchedCount == 1 {
			return NativeMutationResult{Summary: "已保存 1 条文档"}, nil
		}
	} else {
		result, err := coll.DeleteOne(ctx, filter)
		if err != nil {
			return NativeMutationResult{}, err
		}
		if result.DeletedCount == 1 {
			return NativeMutationResult{Summary: "已删除 1 条文档"}, nil
		}
	}
	return NativeMutationResult{}, fmt.Errorf("文档已变化或不存在，请刷新后重试")
}
