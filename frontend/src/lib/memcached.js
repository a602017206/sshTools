/** 从 stats 文本行计算工作区指标。计数缺失不显示成零，不对累计值推测瞬时速率。 */
export function cacheStats(rows) {
  const values = Object.fromEntries((rows || []).map(row => {
    const index = row.name.indexOf('=');
    return [row.name.slice(0, index), row.name.slice(index + 1)];
  }));
  const hits = Number(values.get_hits);
  const gets = hits + Number(values.get_misses);
  const bytes = Number(values.bytes);
  const capacity = Number(values.limit_maxbytes);
  const pct = (n, total) => Number.isFinite(n) && Number.isFinite(total) && total > 0
    ? (100 * n / total).toFixed(1) + '%' : '—';
  return {
    items: values.curr_items ?? '—', clients: values.curr_connections ?? '—', evicted: values.evictions ?? '—',
    hitRate: pct(hits, gets), usage: pct(bytes, capacity), entries: Object.entries(values)
  };
}

/** 与文本协议的字节限制对齐，键名直接传递，不静默剔除空格。 */
export function validMemcachedKey(key) {
  return !!key && !/[\x00-\x20\x7f]/.test(key) && new TextEncoder().encode(key).length <= 250;
}
