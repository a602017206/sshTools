// 分组只作用于已经返回的键，不用前缀拼接新的 MATCH。
export function redisDirectory(keys, prefix, search, grouped) {
  const groups = new Map();
  const items = [];
  const needle = search.toLowerCase();
  let count = 0;
  for (const key of keys) {
    // 与目录同名的键（如 "user:"）作为上一级的叶子，不能重复显示成空白行。
    if (prefix && key.name === prefix) continue;
    if (!key.name.toLowerCase().includes(needle) || !key.name.startsWith(prefix)) continue;
    count++;
    const colon = grouped ? key.name.indexOf(':', prefix.length) : -1;
    if (colon < 0 || colon === key.name.length - 1) items.push(key);
    else {
      const path = key.name.slice(0, colon + 1);
      groups.set(path, (groups.get(path) || 0) + 1);
    }
  }
  return { items, count, groups: [...groups].sort(([a], [b]) => a.localeCompare(b)) };
}

export function parseRedisInfo(raw) {
  if (typeof raw !== 'string') throw new Error('无法识别 INFO 响应');
  const info = Object.create(null);
  const databases = [];
  for (const line of raw.split(/\r?\n/)) {
    const colon = line.indexOf(':');
    if (colon <= 0 || line.startsWith('#')) continue;
    const key = line.slice(0, colon);
    const value = line.slice(colon + 1);
    info[key] = value;
    if (/^db\d+$/.test(key)) {
      const fields = Object.fromEntries(value.split(',').map(pair => pair.split('=')));
      if (!Number.isFinite(Number(fields.keys))) continue;
      databases.push({ id: key.slice(2), keys: Number(fields.keys), expires: Number(fields.expires ?? 0), ttl: Number(fields.avg_ttl ?? 0) });
    }
  }
  const hits = Number(info.keyspace_hits), misses = Number(info.keyspace_misses);
  const hitRate = hits + misses > 0 ? (100 * hits / (hits + misses)).toFixed(1) + '%' : '—';
  return { info, databases, hitRate };
}

export function keyType(key) {
  const type = String(key.keyType || 'unknown').toLowerCase();
  return type === 'rejson-rl' ? 'json' : type;
}

export function keyTypeCounts(keys) {
  const counts = new Map();
  for (const key of keys) {
    const type = keyType(key);
    counts.set(type, (counts.get(type) || 0) + 1);
  }
  return counts;
}

// 分隔符是字面字符。目录和同名的实际键分开存放，叶子始终引用完整键名。
export function buildKeyTree(keys, keyword, type, separator) {
  const needle = keyword.toLowerCase();
  const root = { groups: new Map(), leaves: [], count: 0 };
  const paths = [];
  for (const key of keys) {
    if ((type && keyType(key) !== type) || !key.name.toLowerCase().includes(needle)) continue;
    let parent = root;
    let start = 0;
    root.count++;
    // 极深键名的剩余部分作为一个叶子显示。
    for (let depth = 0; separator && depth < 64; depth++) {
      const pos = key.name.indexOf(separator, start);
      if (pos < 0 || pos === key.name.length - 1) break;
      const path = key.name.slice(0, pos + 1);
      if (!parent.groups.has(path)) {
        parent.groups.set(path, { path, label: key.name.slice(start, pos + 1), count: 0, groups: new Map(), leaves: [] });
        paths.push(path);
      }
      parent = parent.groups.get(path);
      parent.count++;
      start = pos + 1;
    }
    parent.leaves.push({ key, label: key.name.slice(start) });
  }
  return { root, paths };
}

export function visibleKeyRows(tree, expanded, inverse = false) {
  const rows = [];
  function visit(node, depth) {
    for (const child of node.groups.values()) {
      const open = expanded.has(child.path) !== inverse;
      rows.push({ ...child, depth, open, id: 'd:' + child.path });
      if (open) visit(child, depth + 1);
    }
    for (const leaf of node.leaves) rows.push({ ...leaf, depth, id: 'k:' + leaf.key.name });
  }
  visit(tree.root, 0);
  return rows;
}
