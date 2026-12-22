package tunnel

import (
	"fmt"
	"sync"

	"AHaSSHTools/internal/config"
)

// SSHConn 抽象一条后台 SSH 连接：既能建立通道，也能在服务器侧监听（远程转发）。
type SSHConn interface {
	Dials() Dialer
	Listener() RemoteListenerFactory
	Close() error
}

// SSHDialer 建立后台 SSH 连接。
type SSHDialer func(cfg *config.ConnectionConfig) (SSHConn, error)

// RuleState 是规则当前运行状态。
type RuleState = RuleStatus

// TunnelState 是一条隧道的对外状态。
type TunnelState struct {
	ID        string      `json:"id"`
	Running   bool        `json:"running"`
	Error     string      `json:"error,omitempty"`
	Connected bool        `json:"connected"`
	Rules     []RuleState `json:"rules"`
}

type runtimeEntry struct {
	conn   SSHConn
	engine *Engine
	err    string
}

// Runtime 按隧道连接 ID 管理后台 SSH 连接与规则引擎。
type Runtime struct {
	mu      sync.Mutex
	dial    SSHDialer
	entries map[string]*runtimeEntry
	closed  bool
}

func NewRuntime(dial SSHDialer) *Runtime {
	return &Runtime{dial: dial, entries: map[string]*runtimeEntry{}}
}

// Start 启动整条隧道：建立后台 SSH 连接，然后按配置启动规则。
// 单条规则失败只记入该规则错误，不回滚已启动的规则。
func (r *Runtime) Start(tunnel *config.ConnectionConfig, server *config.ConnectionConfig) error {
	if tunnel == nil || server == nil {
		return fmt.Errorf("隧道或服务器配置缺失")
	}
	if err := config.ValidateTunnelRules(tunnel.TunnelRules); err != nil {
		return err
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return fmt.Errorf("隧道运行时已关闭")
	}
	if entry := r.entries[tunnel.ID]; entry != nil {
		r.mu.Unlock()
		return fmt.Errorf("隧道「%s」已在运行", tunnel.Name)
	}
	r.mu.Unlock()

	conn, err := r.dial(server)
	if err != nil {
		return fmt.Errorf("建立 SSH 连接失败: %w", err)
	}

	engine := NewEngine(conn.Dials(), conn.Listener())
	entry := &runtimeEntry{conn: conn, engine: engine}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		engine.Close()
		_ = conn.Close()
		return fmt.Errorf("隧道运行时已关闭")
	}
	r.entries[tunnel.ID] = entry
	r.mu.Unlock()

	for _, rule := range tunnel.TunnelRules {
		_ = engine.StartRule(rule)
	}
	return nil
}

// Stop 停止隧道并关闭后台连接。
func (r *Runtime) Stop(id string) error {
	r.mu.Lock()
	entry := r.entries[id]
	delete(r.entries, id)
	r.mu.Unlock()
	if entry == nil {
		return nil
	}
	entry.engine.Close()
	return entry.conn.Close()
}

// StartRule 单条规则启停，规则不存在于隧道配置时返回错误。
func (r *Runtime) StartRule(tunnel *config.ConnectionConfig, ruleID string) error {
	r.mu.Lock()
	entry := r.entries[tunnel.ID]
	r.mu.Unlock()
	if entry == nil {
		return fmt.Errorf("隧道「%s」未启动", tunnel.Name)
	}
	rule, ok := findRule(tunnel.TunnelRules, ruleID)
	if !ok {
		return fmt.Errorf("规则不存在: %s", ruleID)
	}
	return entry.engine.StartRule(rule)
}

func (r *Runtime) StopRule(tunnelID, ruleID string) error {
	r.mu.Lock()
	entry := r.entries[tunnelID]
	r.mu.Unlock()
	if entry == nil {
		return fmt.Errorf("隧道未启动")
	}
	return entry.engine.StopRule(ruleID)
}

// State 返回隧道运行状态；未运行时返回配置中的规则与未运行状态。
func (r *Runtime) State(tunnel *config.ConnectionConfig) TunnelState {
	state := TunnelState{ID: tunnel.ID, Rules: make([]RuleState, 0, len(tunnel.TunnelRules))}
	r.mu.Lock()
	entry := r.entries[tunnel.ID]
	r.mu.Unlock()
	if entry == nil {
		for _, rule := range tunnel.TunnelRules {
			state.Rules = append(state.Rules, RuleState{Rule: rule})
		}
		return state
	}
	state.Running = true
	state.Connected = true
	state.Error = entry.err
	state.Rules = entry.engine.List()
	return state
}

// CloseAll 停止全部隧道，应用退出时调用。
func (r *Runtime) CloseAll() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	ids := make([]string, 0, len(r.entries))
	for id := range r.entries {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		_ = r.Stop(id)
	}
}

func findRule(rules []config.TunnelRule, id string) (config.TunnelRule, bool) {
	for _, rule := range rules {
		if rule.ID == id {
			return rule, true
		}
	}
	return config.TunnelRule{}, false
}
