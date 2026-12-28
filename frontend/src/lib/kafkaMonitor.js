const integer = value => typeof value === 'string' && /^\d+$/.test(value);
export const number = value => value == null || value === '' ? '—' : BigInt(value).toLocaleString('en-US');
export const speed = value => value == null ? '—' : value.toLocaleString('en-US', { maximumFractionDigits: 2 });
export const timeLabel = value => new Date(value).toLocaleTimeString('zh-CN', { hour12: false });

export function health(p) {
  if (p.leader == null || p.leader < 0) return 'offline';
  if (p.error || !p.replicas?.length || !Array.isArray(p.isr)) return 'unknown';
  if (p.offline?.length || p.replicas.some(id => !p.isr.includes(id))) return 'reduced';
  return 'ok';
}

export const healthLabel = { offline: '无 Leader', unknown: '状态未知', reduced: '副本未同步', ok: '同步正常' };

function summarize(topic, prior, seconds) {
  let total = 0n, delta = 0n, complete = !!topic.partitions.length;
  let comparable = seconds > 0 && prior?.uid === topic.uid && prior?.partitions.length === topic.partitions.length;
  let reduced = 0, offline = 0, unknown = 0, copies = 0, inSync = 0;
  const factors = new Set();
  topic.partitions.forEach((p, i) => {
    const state = health(p);
    if (state === 'offline') offline++;
    if (state === 'unknown') unknown++;
    if (state === 'reduced' || (state === 'offline' && p.replicas?.length > p.isr?.length)) reduced++;
    if (p.replicas?.length) factors.add(p.replicas.length);
    copies += p.replicas?.length || 0;
    inSync += p.isr?.length || 0;
    if (!integer(p.end)) { complete = false; return; }
    const end = BigInt(p.end);
    total += end;
    const prev = prior?.partitions[i];
    if (prev?.id !== p.id || !integer(prev?.end) || BigInt(prev.end) > end) comparable = false;
    else delta += end - BigInt(prev.end);
  });
  return {
    ...topic, reduced, offline, unknown, copies, inSync,
    factor: [...factors].sort((a,b) => a-b).join(' / ') || '—',
    attention: !!(offline || reduced || unknown || topic.error || !topic.partitions.length),
    end: complete ? total : null,
    rate: complete && comparable ? Number(delta) / seconds : null
  };
}

export function clusterSnapshot(raw, previous) {
  if (!Array.isArray(raw?.brokers) || !Array.isArray(raw?.topics) || !Array.isArray(raw?.groups) || !raw.sampledAt) {
    throw Error('未获得完整的 Kafka 集群元数据');
  }
  const prev = raw.cluster === previous?.cluster ? previous : null;
  const seconds = (raw.sampledAt - prev?.sampledAt) / 1000;
  const brokers = raw.brokers.map(b => ({...b, leaders: 0, replicas: 0, synced: 0}));
  const byID = new Map(brokers.map(b => [b.id, b]));
  const topics = raw.topics.map(t => summarize(t, prev?.byName.get(t.name), seconds));
  let partitions = 0, offline = 0, reduced = 0, affected = 0, unknown = 0;
  for (const topic of topics) {
    partitions += topic.partitions.length;
    offline += topic.offline;
    reduced += topic.reduced;
    unknown += topic.unknown;
    if (topic.attention) affected++;
    for (const p of topic.partitions) {
      const leader = byID.get(p.leader);
      if (leader) leader.leaders++;
      for (const id of p.replicas || []) {
        const b = byID.get(id);
        if (b) { b.replicas++; if (p.isr?.includes(id)) b.synced++; }
      }
    }
  }
  const rate = topics.length && topics.length === prev?.topics.length && topics.every(t => t.rate != null)
    ? topics.reduce((n, t) => n + t.rate, 0) : null;
  const byName = new Map(topics.map(t => [t.name, t]));
  return { ...raw, rate, brokers, topics, partitions, offline, reduced, unknown, affected, byName };
}

export function topicRows(topics, search, attention, broker, order) {
  const key = search.trim().toLowerCase();
  const list = topics.filter(t => t.name.toLowerCase().includes(key) && (!attention || t.attention)
    && (broker == null || t.partitions.some(p => p.replicas?.includes(broker))));
  return list.sort((a, b) => {
    if (order === 'health' && a.attention !== b.attention) return a.attention ? -1 : 1;
    if (order === 'partitions' && a.partitions.length !== b.partitions.length) return b.partitions.length - a.partitions.length;
    if (order === 'rate' && a.rate !== b.rate) return (b.rate ?? -1) - (a.rate ?? -1);
    return a.name.localeCompare(b.name);
  });
}

export function lagTotals(rows) {
  let total = 0n, known = 0, worst = null;
  for (const row of rows) {
    if (!integer(row.lag)) continue;
    total += BigInt(row.lag);
    known++;
    if (!worst || BigInt(row.lag) > BigInt(worst.lag)) worst = row;
  }
  return { total: known ? total : null, unknown: rows.length - known, worst };
}

export function visibleLag(rows, search, filter) {
  const key = search.trim().toLowerCase();
  return rows.filter(r => (filter === 'all' || (filter === 'lag' ? BigInt(r.lag || '0') > 0n : !r.commit || r.error)) &&
    [r.topic, r.client, r.host, r.partition].some(s => String(s ?? '').toLowerCase().includes(key)))
    .sort((a,b) => {
      const diff = BigInt(b.lag ?? -1) - BigInt(a.lag ?? -1);
      return diff > 0n ? 1 : diff < 0n ? -1 : a.topic.localeCompare(b.topic) || a.partition - b.partition;
    });
}
