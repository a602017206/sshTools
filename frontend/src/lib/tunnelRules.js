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
  return hostPort(host, rule?.listen_port);
}

function hostPort(host, port) {
  const value = String(host || '').trim();
  return (value.includes(':') && !value.startsWith('[') ? '[' + value + ']' : value) + ':' + (port ?? '');
}

export function tunnelDestination(rule) {
  return rule.kind === 'socks5' ? '由客户端指定' : hostPort(rule.target_host, rule.target_port);
}

export function ruleState(row) {
  return row.running ? 'running' : row.error ? 'error' : 'stopped';
}

export function filterRules(rows, query, kind) {
  const needle = query.trim().toLowerCase();
  return rows.filter(({ rule, error }) =>
    (!kind || rule.kind === kind) && (!needle || [
      rule.name, tunnelRuleKindLabel(rule.kind), tunnelListenAddress(rule), tunnelDestination(rule), error
    ].some(value => value?.toLowerCase().includes(needle))));
}

export function tunnelChanges(previous, next) {
  if (!previous) return [];
  const changes = [];
  if (previous.running !== next.running || previous.connected !== next.connected || previous.error !== next.error) {
    changes.push(tunnelStatusText(next));
  }
  const before = new Map((previous.rules || []).map(row => [row.rule.id, tunnelRuleStatusText(row)]));
  for (const row of next.rules || []) {
    const status = tunnelRuleStatusText(row);
    if (before.get(row.rule.id) !== status) changes.push(row.rule.name + ' · ' + status);
  }
  return changes;
}

// 本地转发和 SOCKS5 共享本机监听端口，远程转发属于服务器端。
export function tunnelDiagnostics(rows) {
  const warnings = new Map();
  const listeners = new Map();
  function warn(rule, text) {
    warnings.set(rule.id, [...(warnings.get(rule.id) || []), text]);
  }
  for (const {rule, error} of rows) {
    const remote = rule.kind === 'remote';
    const side = remote ? '服务器' : '本机';
    const address = String(rule.listen_host || '127.0.0.1').trim().toLowerCase().replace(/^\[|\]$/g,'');
    const wildcard = ['0.0.0.0','::','*'].includes(address);
    const slot = side + ':' + rule.listen_port;
    const others = listeners.get(slot) || [];
    for (const other of others) {
      if (!wildcard && !other.wildcard && address !== other.address) continue;
      warn(rule, side + '监听端口可能与「' + other.rule.name + '」冲突');
      warn(other.rule, side + '监听端口可能与「' + rule.name + '」冲突');
    }
    listeners.set(slot, [...others, { rule, address, wildcard }]);
    if (wildcard) warn(rule, '监听所有接口，请核对访问范围');
    if (!error) continue;
    if (/address already in use|端口.*占用|only one usage/i.test(error)) warn(rule, '请检查' + side + '端口 ' + rule.listen_port + ' 是否已被占用，或更换监听端口');
    else if (/permission denied|administratively prohibited|禁止转发/i.test(error)) warn(rule, '请核对监听权限及 SSH 服务的端口转发设置');
    else if (/cannot assign requested address|not available/i.test(error)) warn(rule, '请确认监听地址属于' + side + '网卡');
    else if (/no such host|lookup |name resolution/i.test(error)) warn(rule, '请检查主机名拼写和 DNS 解析');
    else if (/refused|拒绝连接/i.test(error)) warn(rule, '请核对目标地址及服务是否已启动');
    else if (/timeout|timed out|超时/i.test(error)) warn(rule, '请检查 SSH 连接和目标网络可达性');
  }
  return warnings;
}

/** 将监听端转换为同一台机器可用的客户端地址，通配绑定不能直接作为目标。 */
export function tunnelClientAddress(rule) {
  const host = (rule.listen_host || '127.0.0.1').trim().replace(/^\[|\]$/g, '');
  const local = host === '::' ? '::1' : ['0.0.0.0', '*', ''].includes(host) ? '127.0.0.1' : host;
  return hostPort(local, rule.listen_port);
}

/** 只生成可复制的连接示例，不读取密码，不调用进程。非标准主机名不插入命令。 */
export function tunnelClientExamples(rule, server) {
  if (!/^\d+$/.test(String(rule.listen_port))) return [];
  const address = tunnelClientAddress(rule);
  const port = Number(rule.listen_port);
  const host = address.slice(0, address.lastIndexOf(':')).replace(/^\[|\]$/g, '');
  const validHost = value => /^[a-zA-Z0-9_:][a-zA-Z0-9_.:-]*$/.test(value);
  if (!validHost(host) || !Number.isInteger(port) || port < 1 || port > 65535) return [];
  const examples = [['TCP 连通性', 'nc -vz ' + host + ' ' + port]];
  if (rule.kind === 'socks5') {
    examples.push(['SOCKS5 代理', 'socks5h://' + address]);
  } else {
    const clients = {
      3306: ['MySQL', 'mysql -h ' + host + ' -P ' + port + ' -u USER -p'],
      5432: ['PostgreSQL', 'psql -h ' + host + ' -p ' + port + ' -U USER -d DATABASE'],
      6379: ['Redis 协议', 'redis-cli -h ' + host + ' -p ' + port],
      27017: ['MongoDB', 'mongosh mongodb://' + address],
      22: ['SSH', 'ssh -p ' + port + ' USER@' + host],
      443: ['HTTPS', 'https://' + address],
      80: ['HTTP', 'http://' + address],
      8080: ['HTTP', 'http://' + address],
      9200: ['搜索服务', 'http://' + address]
    };
    const client = clients[Number(rule.target_port)];
    if (client) examples.push(client);
  }
  const user = server?.username || server?.user || '';
  const sshPort = Number(server?.port || 22);
  const targetPort = Number(rule.target_port);
  const listen = tunnelListenAddress(rule);
  const target = tunnelDestination(rule);
  if (server?.host && validHost(server.host) && /^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$/.test(user)
    && Number.isInteger(sshPort) && sshPort > 0 && sshPort <= 65535 && /^[a-zA-Z0-9_.*:\[\]-]+$/.test(listen)
    && (rule.kind === 'socks5' || (validHost(String(rule.target_host || '').replace(/^\[|\]$/g, '')) && Number.isInteger(targetPort)
      && targetPort > 0 && targetPort <= 65535 && /^[a-zA-Z0-9_.:\[\]-]+$/.test(target)))) {
    const flag = rule.kind === 'remote' ? '-R' : rule.kind === 'socks5' ? '-D' : '-L';
    const spec = listen + (rule.kind === 'socks5' ? '' : ':' + target);
    examples.push(['OpenSSH 转发', "ssh -N -o ExitOnForwardFailure=yes -p " + sshPort + ' ' + flag + " '" + spec + "' " + user + '@' + server.host]);
  }
  return examples;
}
