package copilot

import (
	"strings"
	"testing"
)

func TestNativeWorkspacePrompts(t *testing.T) {
	for kind, keyword := range map[string]string{"redis": "SCAN", "elasticsearch": "DSL", "opensearch": "epoch_millis", "kafka": "ISR"} {
		req := ChatRequest{DBType: kind}
		prompt := systemPromptForRequest(req)
		if !strings.Contains(prompt, keyword) || !strings.Contains(prompt, "native_query") {
			t.Errorf("%s 缺少对应工作区提示", kind)
		}
		if kind == "redis" {
			continue
		}
		for _, spec := range toolsForRequest(req) {
			prompt += " " + spec.Description
		}
		if strings.Contains(prompt, "Redis") {
			t.Errorf("%s 混入缓存提示", kind)
		}
	}
}
