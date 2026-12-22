package config

import (
	"fmt"
	"strconv"
	"strings"
)

// 隧道规则类型
const (
	TunnelKindLocal  = "local"
	TunnelKindRemote = "remote"
	TunnelKindSOCKS5 = "socks5"
)

// TunnelRule 表示一条端口转发或代理规则。
type TunnelRule struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	ListenHost string `json:"listen_host"`
	ListenPort int    `json:"listen_port"`
	TargetHost string `json:"target_host,omitempty"`
	TargetPort int    `json:"target_port,omitempty"`
}

func (r TunnelRule) listenAddr() string {
	return r.ListenHost + ":" + strconv.Itoa(r.ListenPort)
}

func (r TunnelRule) targetAddr() string {
	return r.TargetHost + ":" + strconv.Itoa(r.TargetPort)
}

func validPort(port int) bool {
	return port >= 1 && port <= 65535
}

func validKind(kind string) bool {
	return kind == TunnelKindLocal || kind == TunnelKindRemote || kind == TunnelKindSOCKS5
}

// ValidateTunnelRules 校验隧道规则集合，任何一条不合法都拒绝保存。
func ValidateTunnelRules(rules []TunnelRule) error {
	if len(rules) == 0 {
		return fmt.Errorf("至少需要一条转发规则")
	}
	seen := make(map[string]string, len(rules))
	ids := make(map[string]struct{}, len(rules))
	for index, rule := range rules {
		label := fmt.Sprintf("第 %d 条规则", index+1)
		if !validKind(rule.Kind) {
			return fmt.Errorf("%s 的类型无效: %s", label, rule.Kind)
		}
		if strings.TrimSpace(rule.Name) == "" {
			return fmt.Errorf("%s 缺少名称", label)
		}
		if strings.TrimSpace(rule.ListenHost) == "" {
			return fmt.Errorf("%s 缺少监听地址", label)
		}
		if !validPort(rule.ListenPort) {
			return fmt.Errorf("%s 的监听端口必须在 1-65535 之间", label)
		}
		if rule.Kind == TunnelKindLocal || rule.Kind == TunnelKindRemote {
			if strings.TrimSpace(rule.TargetHost) == "" {
				return fmt.Errorf("%s 缺少目标地址", label)
			}
			if !validPort(rule.TargetPort) {
				return fmt.Errorf("%s 的目标端口必须在 1-65535 之间", label)
			}
		}
		if rule.ID != "" {
			if _, duplicated := ids[rule.ID]; duplicated {
				return fmt.Errorf("%s 的规则 ID 重复: %s", label, rule.ID)
			}
			ids[rule.ID] = struct{}{}
		}
		addr := rule.listenAddr()
		if owner, duplicated := seen[addr]; duplicated {
			return fmt.Errorf("%s 监听地址与「%s」重复: %s", label, owner, addr)
		}
		seen[addr] = rule.Name
	}
	return nil
}
