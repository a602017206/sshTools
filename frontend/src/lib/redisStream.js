export const streamActions = {
  add:'新增消息', delete:'删除消息', create_group:'新建消费组', set_id:'设置投递位置',
  destroy_group:'删除消费组', create_consumer:'新建消费者', delete_consumer:'删除消费者',
  ack:'确认消息', claim:'转交消息'
};

export const streamWarnings = {
  delete:'将从 Stream 删除消息正文。消费组的待确认记录可能仍会保留。',
  set_id:'调整投递位置可能跳过或重复投递消息，已有待确认记录不会清除。',
  destroy_group:'将移除该组的所有消费者、投递位置和待确认记录，消息正文保留。',
  delete_consumer:'将从当前消费组移除此消费者。仍有待确认消息时无法删除。',
  ack:'请确认业务处理已经完成。确认后该消息将移出本组待确认列表，正文保留。',
  claim:'消息将转给目标消费者，空闲时间重新计时。请先确认原消费者已停止处理。'
};

export function formatIdle(ms) {
  if (!Number.isFinite(ms) || ms < 0) return '—';
  if (ms < 1000) return ms + ' 毫秒';
  if (ms < 60000) return Math.floor(ms / 1000) + ' 秒';
  if (ms < 3600000) return Math.floor(ms / 60000) + ' 分钟';
  return (ms / 3600000).toFixed(1) + ' 小时';
}

// 搜索可能连续遇到无匹配的批次。只保存当前页和下一页的字符串 ID。
export async function streamPage(query, params, current, progress) {
  const items = [];
  let next = params.cursor;
  let scanned = 0;
  let total;
  do {
    const page = await query({ ...params, cursor:next, count:params.count - items.length });
    if (!current()) return null;
    if (!Array.isArray(page.items) || (page.next && next === page.next) || items.length + page.items.length > params.count) {
      throw new Error('Stream 分页结果异常，请刷新');
    }
    items.push(...page.items);
    scanned += page.scanned ?? page.items.length;
    total = page.total;
    progress(scanned);
    next = page.next;
  } while (next && items.length < params.count);
  return { items, total, next };
}

export function streamPayload(change, fields, seconds) {
  const result = { ...change };
  if (change.action === 'add') {
    if (fields.some(f => !f.name)) throw new Error('请填写每个字段的名称');
    result.fields = fields.map(({ name, value }) => ({ name, value }));
    result.id = change.id.trim() || '*';
  }
  if (change.action === 'claim') {
    if (!change.target || change.target === change.consumer) throw new Error('请选择其他消费者');
    if (!/^\d+$/.test(seconds) || Number(seconds) > 9223372036) throw new Error('请填写有效的非负整数秒数');
    result.minIdle = Number(seconds) * 1000;
  }
  return result;
}
