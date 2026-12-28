import { parseRedisInfo } from './redisBrowser.js';

export function metric(value) {
  if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null;
  const n = Number(value);
  return Number.isFinite(n) && n >= 0 ? n : null;
}
export function fmt(value, suffix = '', digits = 1) {
  return metric(value) == null ? '—' : Number(value).toLocaleString('en-US', { maximumFractionDigits: digits }) + suffix;
}
export function bytes(value) {
  if (metric(value) == null) return '—';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  const i = Math.min(units.length-1, Math.floor(Math.log2(Math.max(value,1))/10));
  return fmt(value / 1024 ** i, ' ' + units[i]);
}
export function percent(value, total) {
  return metric(total) > 0 && metric(value) != null ? Math.min(100, 100 * value / total) : null;
}
export const clock = at => new Date(at).toLocaleTimeString('zh-CN', { hour12: false });
export const addPoint = (history, point) => [...history.slice(-39), point];

export function redisSnapshot(raw) {
  const { info, databases, hitRate } = parseRedisInfo(raw.info);
  if (!Object.keys(info).length) throw Error('INFO 未返回有效字段');
  const cluster = raw.cluster_info ? parseRedisInfo(raw.cluster_info).info : {};
  const nodes = (raw.cluster_nodes || '').split(/\r?\n/).filter(Boolean).map(line => {
    const [id, addr, flags, parent, , , , link, ...slots] = line.trim().split(/\s+/);
    if (!link) return null;
    const roles = flags.split(',');
    return {
      id, addr:addr.split('@')[0], parent, link, slots:slots.join(', '),
      self:roles.includes('myself'), primary:roles.includes('master'),
      problem:link !== 'connected' || roles.some(r => ['fail', 'fail?', 'noaddr', 'handshake'].includes(r))
    };
  }).filter(Boolean);
  const replicas = Object.entries(info).filter(([key]) => /^slave\d+$/.test(key))
    .map(([,value]) => Object.fromEntries(value.split(',').map(field => field.split('='))));
  const warnings = [];
  if (metric(info.blocked_clients) > 0) warnings.push(fmt(info.blocked_clients) + ' 个阻塞客户端');
  if (info.master_link_status === 'down') warnings.push('上游连接已断开');
  if (replicas.some(r => r.state !== 'online')) warnings.push('有副本未上线');
  if (info.rdb_last_bgsave_status === 'err') warnings.push('最近一次 RDB 保存失败');
  if (info.aof_enabled === '1' && info.aof_last_write_status === 'err') warnings.push('最近一次 AOF 写入失败');
  if (cluster.cluster_state === 'fail') warnings.push('集群状态异常');
  if (nodes.some(n => n.problem)) warnings.push('有异常集群节点');
  const memory = percent(info.used_memory, info.maxmemory);
  if (memory >= 85) warnings.push('已使用至少 85% 的内存限额');
  const hits = metric(info.keyspace_hits), misses = metric(info.keyspace_misses);
  const keys = databases.length || /# Keyspace/i.test(raw.info) ? databases.reduce((n,d) => n+d.keys,0) : null;
  return {
    info, cluster, nodes, replicas, databases, keys, hitRate, hits, misses, memory, warnings,
    hitPercent: hits == null || misses == null ? null : percent(hits,hits+misses),
    partial:[raw.infoError,raw.nodesError].filter(Boolean).join(' · '),
    time:Date.now(), ops:metric(info.instantaneous_ops_per_sec), memoryMB:metric(info.used_memory) == null ? null : info.used_memory/1048576,
    input:metric(info.instantaneous_input_kbps), output:metric(info.instantaneous_output_kbps)
  };
}

export const esStatsPath = '/_nodes/stats/indices/indexing,search?filter_path=_nodes.failed,nodes.*.indices.indexing.index_total,nodes.*.indices.search.query_total';

export function esPoint(stats, overview, previous, time = Date.now()) {
  const entries = Object.entries(stats?.nodes || {});
  const counts = !entries.length || stats?._nodes?.failed > 0 ? null : new Map(entries.map(([id, n]) => [
    id, { writes:metric(n.indices?.indexing?.index_total), searches:metric(n.indices?.search?.query_total) }
  ]));
  const identity = overview?.clusterId || overview?.clusterName;
  const elapsed = (time - previous?.time)/1000;
  function rate(key) {
    if (!counts || counts.size !== previous?.counts?.size || previous.identity !== identity || !(elapsed > 0)) return null;
    let delta = 0;
    for (const [id, row] of counts) {
      const before = previous.counts.get(id)?.[key];
      if (row[key] == null || before == null || row[key] < before) return null;
      delta += row[key] - before;
    }
    return delta/elapsed;
  }
  function peak(key) {
    const values = (overview?.nodes || []).map(n => metric(n[key])).filter(n => n != null && n <= 100);
    return values.length ? Math.max(...values) : null;
  }
  return { time, identity, counts, writes:rate('writes'), searches:rate('searches'), heap:peak('heap.percent'), cpu:peak('cpu') };
}

export function shardRows(rows, state, keyword, node) {
  const key = keyword.trim().toLowerCase();
  return rows.filter(r => (!node || node === r.node) &&
    (!state || (state === 'attention' ? r.state !== 'STARTED' : r.state === state)) &&
    (!key || [r.index,r.node,r['unassigned.reason']].some(v => v?.toLowerCase().includes(key))));
}
