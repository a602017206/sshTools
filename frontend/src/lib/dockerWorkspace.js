/** Docker 工作区纯函数（便于单测）。 */

const TRANSPORT_LABELS = { local: '本机', ssh: 'SSH', tcp: 'TCP' };

export function dockerTransportOf(asset) {
  const metadata = asset?.metadata || {};
  const explicit = String(metadata.transport || '').toLowerCase();
  if (explicit) return explicit;
  if (metadata.ssh_connection_id) return 'ssh';
  if (asset?.host) return 'tcp';
  return 'local';
}

export function dockerTransportLabel(asset) {
  const transport = dockerTransportOf(asset);
  return TRANSPORT_LABELS[transport] || transport;
}

/** 列表 Status 以 "Up" 开头、或 Inspect 的 State/Status 为 "running" 时视为运行中。 */
export function isContainerRunning(container) {
  const status = String(container?.Status || container?.status || '').trim();
  if (/^up\b/i.test(status) || /^running\b/i.test(status)) return true;
  return /^running\b/i.test(String(container?.State || container?.state || '').trim());
}

export function containerField(container, key) {
  if (!container) return '';
  return container[key] ?? container[key.toLowerCase()] ?? '';
}

export function containerKey(container) {
  return String(containerField(container, 'FullID') || containerField(container, 'ID') || containerField(container, 'Name'));
}

// 仅在 Docker 明确报告目标不存在时核对最新列表。不能凭名称改用重建后的实例。
export async function inspectContainerWithRefresh(id, inspect, refresh, isCurrent) {
  let detail;
  try {
    detail = await inspect(id);
  } catch (error) {
    const message = String(error?.message || error);
    if (!isCurrent() || !/\bno such (?:container|object)\b/i.test(message)) throw error;
    const list = await refresh();
    if (!isCurrent() || !Array.isArray(list)) throw error;
    if (!list.some(row => containerKey(row) === id)) return null;
    detail = await inspect(id);
  }
  if (!detail) throw new Error('Docker 未返回容器详情');
  return detail;
}

export function formatContainerCreated(seconds) {
  const value = Number(seconds);
  if (!value || value <= 0) return '-';
  const d = new Date(value * 1000);
  const pad = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** 后端若返回 via: cli 的容器行，则提示 CLI 回退。 */
export function usedCliFallback(containers) {
  return (containers || []).some((item) => String(item?.via || item?.Via || '').toLowerCase() === 'cli');
}

export function visibleContainers(containers, onlyRunning) {
  const list = containers || [];
  return onlyRunning ? list.filter(isContainerRunning) : list;
}

export const DEFAULT_DOCKER_DETAIL_WIDTH = 420;
export const MIN_DOCKER_DETAIL_WIDTH = 320;
export const MAX_DOCKER_DETAIL_WIDTH = 720;

/** 将详情侧栏宽度夹到规格范围，并可选按主区宽度限制为约 55%。 */
export function clampDockerDetailWidth(width, mainWidth) {
  const raw = Number(width);
  const base = Number.isFinite(raw) ? raw : DEFAULT_DOCKER_DETAIL_WIDTH;
  let next = Math.min(MAX_DOCKER_DETAIL_WIDTH, Math.max(MIN_DOCKER_DETAIL_WIDTH, base));
  const main = Number(mainWidth);
  if (Number.isFinite(main) && main > 0) {
    const cap = Math.max(MIN_DOCKER_DETAIL_WIDTH, Math.floor(main * 0.55));
    next = Math.min(next, Math.min(MAX_DOCKER_DETAIL_WIDTH, cap));
    next = Math.max(MIN_DOCKER_DETAIL_WIDTH, next);
  }
  return next;
}

export function containerSearchText(container) {
  if (!container) return '';
  const parts = [
    containerField(container, 'Name'),
    containerField(container, 'Image'),
    containerField(container, 'Status'),
    containerField(container, 'Ports'),
    containerKey(container),
    formatContainerCreated(containerField(container, 'Created')),
  ];
  return parts.map((p) => String(p ?? '')).join(' ');
}

export function filterContainersByQuery(list, query) {
  const q = String(query ?? '').trim().toLowerCase();
  const rows = list || [];
  if (!q) return rows;
  return rows.filter((c) => containerSearchText(c).toLowerCase().includes(q));
}

// 异常与运行中允许重叠，比如仍在运行但健康检查失败的容器。
export function containerAttention(row) {
  return /\bunhealthy\b|^restarting\b|^dead\b|^exited \([1-9]\d*\)/i.test(containerField(row, 'Status'));
}

export function containerGroup(row, id) {
  const status = containerField(row, 'Status');
  switch (id) {
    case 'running': return isContainerRunning(row) && !/\bpaused\b/i.test(status);
    case 'stopped': return /^(exited|created|dead|stopped)\b/i.test(status);
    case 'paused': return /\bpaused\b/i.test(status);
    case 'attention': return containerAttention(row);
    default: return true;
  }
}

export function sortContainers(rows, sort) {
  if (!sort) return rows;
  const name = row => String(containerField(row, 'Name'));
  return [...rows].sort((a, b) => {
    if (sort === 'newest') return Number(containerField(b, 'Created')) - Number(containerField(a, 'Created'));
    if (sort === 'image') return String(containerField(a, 'Image')).localeCompare(String(containerField(b, 'Image')));
    return name(a).localeCompare(name(b), 'zh-CN', { numeric: true });
  });
}

/** 提取 Inspect 可共享的诊断项，避免把命令行和环境变量写进诊断报告。 */
export function dockerDiagnostics(detail) {
  if (!detail) return [];
  const rows = [];
  const running = isContainerRunning(detail);
  if (detail.Health) rows.push(['健康检查', detail.Health]);
  if (detail.RestartCount != null) rows.push(['重启次数', String(detail.RestartCount)]);
  if (detail.RestartPolicy) rows.push(['重启策略', detail.RestartPolicy]);
  if (!running && detail.ExitCode != null && /exited|dead|restarting/i.test(detail.State || detail.Status)) {
    rows.push(['退出码', String(detail.ExitCode)]);
  }
  if (detail.OOMKilled) rows.push(['内存不足', '进程被 OOM 终止']);
  if (detail.MemoryLimit != null) rows.push(['内存上限', detail.MemoryLimit > 0 ? detail.MemoryLimit / 1048576 + ' MiB' : '未设置']);
  if (detail.NanoCPUs != null) rows.push(['CPU 配额', detail.NanoCPUs > 0 ? detail.NanoCPUs / 1e9 + ' 核' : '未设置 NanoCPUs']);
  for (const [label, time] of [['最近启动', detail.StartedAt], ['最近退出', detail.FinishedAt]]) {
    if (Date.parse(time) > 0) rows.push([label, formatContainerCreated(Date.parse(time) / 1000)]);
  }
  return rows;
}

/** 只搜索变量名。未主动显示时，变量值不进入 DOM。 */
export function dockerEnvironment(entries, search, reveal) {
  const needle = search.trim().toLowerCase();
  return entries.flatMap(entry => {
    const name = entry.split('=', 1)[0];
    return name.toLowerCase().includes(needle) ? [reveal ? entry : name + '=••••••'] : [];
  });
}
