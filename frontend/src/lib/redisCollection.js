// 游标按字符串透传，避免 JS 将 64 位游标转成不精确的浮点数。
export async function readCollectionPage(query, { type, search, size, cursor }, current, progress) {
  const items = [];
  let scanned = 0;
  let total = 0;
  let next = cursor;
  let bytes = 0;
  const encoder = new TextEncoder();
  do {
    const response = await query({ mode:'collection', type, search, count:size - items.length, cursor:next });
    if (!current()) return null;
    const page = JSON.parse(response.content);
    if (!Array.isArray(page.items) || page.items.length + items.length > size || (page.next && page.next === next)) {
      throw new Error('集合分页响应无效，请刷新后重试');
    }
    scanned += page.scanned;
    total = page.total;
    for (const row of page.items) {
      items.push(row);
      bytes += encoder.encode(row.field || '').length + encoder.encode(row.value).length;
    }
    next = page.next;
    progress(scanned, total);
  } while (next && items.length < size && bytes < 2 * 1024 * 1024);
  return { items, total, next };
}

export function collectionChange(type, length, action, original, draft) {
  if (action === 'ttl') {
    const ttl = draft.ttl;
    if (ttl !== '' && (!/^[1-9]\d*$/.test(ttl) || Number(ttl) > 9223372036)) {
      throw new Error('过期时间应为正整数秒，留空表示永不过期');
    }
    return { type, action, ttlSeconds:Number(ttl) };
  }
  const change = { type, length, action };
  if (action !== 'add') {
    if (!original || original.readOnly) throw new Error('无法修改只读预览');
    change.original = original;
  }
  if (action === 'add' || action === 'edit') {
    change.value = draft.value;
    if (type === 'hash') change.field = draft.field;
    if (type === 'list' && action === 'add') change.head = draft.head;
    if (type === 'zset') {
      const score = draft.score.trim();
      if (!/^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i.test(score) && !/^[+-]?inf$/i.test(score)) {
        throw new Error('请输入有效的分数');
      }
      change.score = score;
    }
  }
  return change;
}

export function isJsonContainer(text) {
  if (!/^\s*[[{]/.test(text)) return false;
  try { JSON.parse(text); return true; } catch { return false; }
}
