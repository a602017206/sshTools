package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// 监控只访问当前实例。集群拓扑命令由这里固定，不放开 CLI 的 CLUSTER 限制。
func (s *redisNativeSession) DescribeSession(ctx context.Context) (NativeResourceDetails, error) {
	read := func(ctx context.Context, args ...any) (string, error) {
		response, err := s.client.DoCommand(ctx, args)
		if err != nil {
			return "", err
		}
		var data struct {
			Result string `json:"result"`
		}
		if err := json.Unmarshal([]byte(response.Content), &data); err != nil || data.Result == "" {
			return "", fmt.Errorf("Redis %v 未返回有效监控数据", args)
		}
		return data.Result, nil
	}
	info, err := read(ctx, "INFO")
	if err != nil {
		return NativeResourceDetails{}, err
	}
	snapshot := map[string]string{"info": info}
	if strings.Contains("\n"+strings.ReplaceAll(info, "\r\n", "\n")+"\n", "\ncluster_enabled:1\n") {
		extra, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		for _, kind := range []string{"info", "nodes"} {
			value, err := read(extra, "CLUSTER", strings.ToUpper(kind))
			if err != nil {
				snapshot[kind+"Error"] = err.Error()
				continue
			}
			snapshot["cluster_"+kind] = value
		}
	}
	raw, err := json.Marshal(snapshot)
	return NativeResourceDetails{Kind: NativeResourceKindCollection, Name: "Redis", Summary: "实例监控", Content: string(raw)}, err
}
