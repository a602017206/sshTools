package tunnel

import (
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"

	"AHaSSHTools/internal/config"
)

// Dialer 负责经 SSH 连接建立到目标地址的通道。
type Dialer interface {
	Dial(network, addr string) (net.Conn, error)
}

// RemoteListenerFactory 在 SSH 服务器侧监听端口（远程转发）。
type RemoteListenerFactory interface {
	Listen(network, addr string) (net.Listener, error)
}

type netDialer struct{}

func (netDialer) Dial(network, addr string) (net.Conn, error) { return net.Dial(network, addr) }

// RuleStatus 描述一条规则的运行状态。
type RuleStatus struct {
	Rule    config.TunnelRule `json:"rule"`
	Running bool              `json:"running"`
	Error   string            `json:"error,omitempty"`
}

type ruleEntry struct {
	rule  config.TunnelRule
	ln    net.Listener
	conns map[net.Conn]struct{}
	last  string
}

func (e *ruleEntry) listenAddr() string {
	return net.JoinHostPort(e.rule.ListenHost, strconv.Itoa(e.rule.ListenPort))
}

// Engine 管理同一隧道内的多条规则；规则启停互不影响。
type Engine struct {
	mu     sync.Mutex
	ssh    Dialer
	local  Dialer
	remote RemoteListenerFactory
	closed bool
	rules  map[string]*ruleEntry
	order  []string
}

func NewEngine(sshDialer Dialer, remote RemoteListenerFactory) *Engine {
	return &Engine{
		ssh:    sshDialer,
		local:  netDialer{},
		remote: remote,
		rules:  map[string]*ruleEntry{},
	}
}

func validKind(kind string) bool {
	return kind == config.TunnelKindLocal || kind == config.TunnelKindRemote || kind == config.TunnelKindSOCKS5
}

// StartRule 启动一条规则；失败仅影响该规则。
func (e *Engine) StartRule(rule config.TunnelRule) error {
	if !validKind(rule.Kind) {
		return fmt.Errorf("不支持的规则类型: %s", rule.Kind)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return fmt.Errorf("隧道已关闭")
	}
	entry := e.rules[rule.ID]
	if entry != nil && entry.ln != nil {
		return fmt.Errorf("规则「%s」已在运行", rule.Name)
	}
	// 首次监听失败也要保留规则，否则界面会少算总数，且无法重试。
	if entry == nil {
		entry = &ruleEntry{conns: make(map[net.Conn]struct{})}
		e.rules[rule.ID] = entry
		e.order = append(e.order, rule.ID)
	}
	entry.rule = rule
	failed := func(err error) error {
		entry.last = err.Error()
		return err
	}
	addr := net.JoinHostPort(rule.ListenHost, strconv.Itoa(rule.ListenPort))
	for id, other := range e.rules {
		if id == rule.ID || other.ln == nil {
			continue
		}
		if other.listenAddr() == addr {
			return failed(fmt.Errorf("监听地址 %s 已被规则「%s」占用", addr, other.rule.Name))
		}
	}

	var ln net.Listener
	var err error
	if rule.Kind == config.TunnelKindRemote {
		if e.remote == nil {
			return failed(fmt.Errorf("远程转发不可用"))
		}
		ln, err = e.remote.Listen("tcp", addr)
	} else {
		ln, err = net.Listen("tcp", addr)
	}
	if err != nil {
		return failed(fmt.Errorf("监听 %s 失败: %w", addr, err))
	}

	entry.ln = ln
	entry.last = ""
	go e.serve(rule.ID, ln)
	return nil
}

// StopRule 停止规则并释放端口与活动连接；未启动的规则静默成功。
func (e *Engine) StopRule(id string) error {
	e.mu.Lock()
	entry := e.rules[id]
	if entry == nil {
		e.mu.Unlock()
		return nil
	}
	ln := entry.ln
	entry.ln = nil
	conns := make([]net.Conn, 0, len(entry.conns))
	for conn := range entry.conns {
		conns = append(conns, conn)
	}
	e.mu.Unlock()

	if ln != nil {
		_ = ln.Close()
	}
	for _, conn := range conns {
		_ = conn.Close()
	}
	return nil
}

// RemoveRule 停止并移除规则。
func (e *Engine) RemoveRule(id string) error {
	if err := e.StopRule(id); err != nil {
		return err
	}
	e.mu.Lock()
	delete(e.rules, id)
	if i := slices.Index(e.order, id); i >= 0 {
		e.order = slices.Delete(e.order, i, i+1)
	}
	e.mu.Unlock()
	return nil
}

func (e *Engine) serve(id string, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		e.mu.Lock()
		entry, ok := e.rules[id]
		if !ok || entry.ln != ln || e.closed {
			e.mu.Unlock()
			_ = conn.Close()
			return
		}
		entry.conns[conn] = struct{}{}
		rule := entry.rule
		e.mu.Unlock()
		go e.handle(id, conn, rule)
	}
}

func (e *Engine) handle(id string, conn net.Conn, rule config.TunnelRule) {
	defer func() {
		_ = conn.Close()
		e.mu.Lock()
		if entry, ok := e.rules[id]; ok {
			delete(entry.conns, conn)
		}
		e.mu.Unlock()
	}()

	if rule.Kind == config.TunnelKindSOCKS5 {
		serveSOCKS5(conn, e.ssh)
		return
	}

	target := net.JoinHostPort(rule.TargetHost, strconv.Itoa(rule.TargetPort))
	dialer := Dialer(e.ssh)
	if rule.Kind == config.TunnelKindRemote {
		dialer = e.local
	}
	upstream, err := dialer.Dial("tcp", target)
	if err != nil {
		e.setError(id, fmt.Sprintf("连接目标 %s 失败: %v", target, err))
		return
	}
	defer upstream.Close()
	e.mu.Lock()
	if entry, ok := e.rules[id]; ok && entry.ln != nil {
		entry.conns[upstream] = struct{}{}
	}
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return
	}
	defer func() {
		e.mu.Lock()
		if entry, ok := e.rules[id]; ok {
			delete(entry.conns, upstream)
		}
		e.mu.Unlock()
	}()
	pipe(conn, upstream)
}

func (e *Engine) setError(id, message string) {
	e.mu.Lock()
	if entry, ok := e.rules[id]; ok {
		entry.last = message
	}
	e.mu.Unlock()
}

// List 返回全部规则及运行状态。
func (e *Engine) List() []RuleStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RuleStatus, 0, len(e.rules))
	for _, id := range e.order {
		entry := e.rules[id]
		out = append(out, RuleStatus{Rule: entry.rule, Running: entry.ln != nil, Error: entry.last})
	}
	return out
}

// Close 停止全部规则；关闭后不再接受启动请求。
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	ids := make([]string, 0, len(e.rules))
	for id := range e.rules {
		ids = append(ids, id)
	}
	e.mu.Unlock()
	for _, id := range ids {
		_ = e.StopRule(id)
	}
}

// pipe 双向转发；任一方向结束即关闭两端，避免协程与连接泄漏。
func pipe(a, b net.Conn) {
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			_ = a.Close()
			_ = b.Close()
		})
	}
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(b, a); done <- struct{}{} }()
	go func() { _, _ = io.Copy(a, b); done <- struct{}{} }()
	<-done
	closeBoth()
	<-done
}
