/**
 * 隧道规则的前端纯逻辑：默认值、校验、后端负载映射与状态文案。
 */

export const TUNNEL_RULE_KINDS = [
  { id: 'local', label: '本地转发', help: '把本机端口经 SSH 转发到服务器可访问的目标' },
  { id: 'remote', label: '远程转发', help: '在 SSH 服务器上监听端口，回连到本机可访问的目标' },
  { id: 'socks5', label: 'SOCKS5', help: '本机提供 SOCKS5 代理，按请求经 SSH 访问不同目标' }
];

let sequence = 0;

export function newTunnelRule(kind = 'local') {
  sequence += 1;
  return {
    id: `rule_${Date.now()}_${sequence}`,
    kind,
    name: '',
    listen_host: '127.0.0.1',
    listen_port: '',
    target_host: kind === 'socks5' ? '' : '127.0.0.1',
    target_port: ''
  };
}

export function ruleNeedsTarget(kind) {
  return kind === 'local' || kind === 'remote';
}

export function tunnelRuleKindLabel(kind) {
  return TUNNEL_RULE_KINDS.find((item) => item.id === kind)?.label || kind;
}

function portValue(value) {
  const port = Number(value);
  return Number.isInteger(port) && port >= 1 && port <= 65535 ? port : null;
}

/** 校验规则集合，返回错误文案；合法时返回空字符串。 */
export function validateTunnelRules(rules) {
  if (!Array.isArray(rules) || rules.length === 0) {
    return '至少需要一条转发规则';
  }
  const seen = new Map();
  for (let index = 0; index < rules.length; index += 1) {
    const rule = rules[index];
    const label = `第 ${index + 1} 条规则`;
    if (!TUNNEL_RULE_KINDS.some((item) => item.id === rule.kind)) {
      return `${label}的类型无效`;
    }
    if (!String(rule.name || '').trim()) {
      return `${label}缺少名称`;
    }
    if (!String(rule.listen_host || '').trim()) {
      return `${label}缺少监听地址`;
    }
    if (portValue(rule.listen_port) === null) {
      return `${label}的监听端口必须在 1-65535 之间`;
    }
    if (ruleNeedsTarget(rule.kind)) {
      if (!String(rule.target_host || '').trim()) {
        return `${label}缺少目标地址`;
      }
      if (portValue(rule.target_port) === null) {
        return `${label}的目标端口必须在 1-65535 之间`;
      }
    }
    const addr = `${String(rule.listen_host).trim()}:${portValue(rule.listen_port)}`;
    if (seen.has(addr)) {
      return `${label}与「${seen.get(addr)}」的监听地址重复：${addr}`;
    }
    seen.set(addr, String(rule.name).trim());
  }
  return '';
}

/** 把界面规则转成后端负载（数值化端口，SOCKS5 不带目标字段）。 */
export function buildTunnelRulesPayload(rules) {
  return (rules || []).map((rule) => ({
    id: rule.id,
    kind: rule.kind,
    name: String(rule.name || '').trim(),
    listen_host: String(rule.listen_host || '').trim(),
    listen_port: Number(rule.listen_port),
    target_host: ruleNeedsTarget(rule.kind) ? String(rule.target_host || '').trim() : '',
    target_port: ruleNeedsTarget(rule.kind) ? Number(rule.target_port) : 0
  }));
}

/** 读取已保存的隧道规则（用于编辑回填）。 */
export function tunnelRulesFromAsset(asset) {
  const rules = asset?.tunnel_rules || asset?.tunnelRules || [];
  return rules.map((rule) => ({
    id: rule.id,
    kind: rule.kind,
    name: rule.name,
    listen_host: rule.listen_host,
    listen_port: String(rule.listen_port),
    target_host: rule.target_host || '',
    target_port: rule.target_port ? String(rule.target_port) : ''
  }));
}

/** 隧道状态文案：后台连接状态 + 规则数量。 */
export function tunnelStatusText(state) {
  if (!state) return '未获取到状态';
  if (!state.running) return state.error ? `未运行 · ${state.error}` : '未运行';
  const total = state.rules?.length || 0;
  const running = (state.rules || []).filter((rule) => rule.running).length;
  const base = state.connected ? '运行中' : '连接中断';
  return `${base} · ${running}/${total} 条规则在转发`;
}

/** 单条规则的状态文案。 */
export function tunnelRuleStatusText(rule) {
  if (rule.running) return '转发中';
  return rule.error ? `错误：${rule.error}` : '已停止';
}

/** 监听地址展示，用于复制给客户端。 */
export function tunnelListenAddress(rule) {
  const host = rule?.listen_host?.trim() ? rule.listen_host.trim() : '127.0.0.1';
  return `${host}:${rule?.listen_port ?? ''}`;
}
