export function jumpPath(assets, jumpId, targetId = '') {
  const path = [];
  const seen = new Set([targetId]);
  while (jumpId) {
    if (seen.has(jumpId)) throw new Error('SSH 跳板存在循环引用');
    if (path.length >= 8) throw new Error('最多支持八台跳板机');
    const item = assets.find(c => c.id === jumpId);
    if (!item || (item.type && item.type !== 'ssh')) throw new Error('跳板机不可用，请重新选择');
    path.unshift(item);
    seen.add(jumpId);
    jumpId = item.metadata?.jump_connection_id;
  }
  return path;
}

export function jumpOptionsFor(assets, targetId) {
  return assets.filter(item => {
    try { jumpPath(assets, item.id, targetId); return true; }
    catch { return false; }
  });
}

export const reconnectDelays = [2, 4, 8, 16, 30];
