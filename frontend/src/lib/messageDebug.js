import { parse, stringify } from 'lossless-json';

export function formatMessage(text) {
  return stringify(parse(text), null, 2);
}

export function messageRoutes(type, metadata) {
  if (type === 'rabbitmq') return [{ label: '默认交换机', route: {} }];
  if (type === 'rocketmq') {
    return (metadata.queues || []).map(({ brokerName, queueId }) => ({
      label: brokerName + ' / ' + queueId, route: { broker: brokerName, partition: queueId }
    }));
  }
  return (metadata.partitions || []).map(({ id }) => ({ label: '分区 ' + id, route: { partition: id } }));
}

export function messagePayload(type, route, { key, value, tag, headers, format }) {
  if (!value || new TextEncoder().encode(value).length > 256 * 1024) throw new Error('消息体不能为空且不能超过 256 KiB');
  if (format === 'JSON') JSON.parse(value);
  if (type === 'rocketmq') return { ...route, key, tag, value };
  const fields = JSON.parse(headers.trim() || '{}');
  if (!fields || typeof fields !== 'object' || Array.isArray(fields) || Object.values(fields).some(v => typeof v !== 'string')) {
    throw new Error('Headers 应为键和值均为字符串的 JSON 对象');
  }
  return { ...route, key, headers: fields, value };
}

export function messageQuery(type, route, start, offset, limit) {
  if (!Number.isInteger(limit) || limit < 1 || limit > 50) throw new Error('请填写 1 到 50 之间的条数');
  if (type === 'rabbitmq') return { limit, requeue: true };
  if (start === 'offset' && !/^\d+$/.test(offset)) throw new Error('Offset 必须为非负整数');
  return { ...route, start, offset: start === 'offset' ? offset : '', limit };
}

// 每次挂载创建一个独立队列，模拟消息不会发送给 Wails 或写入本地存储。
export function createLocalQueue() {
  const pending = new Map();
  let sequence = 0;
  let size = 0;
  return {
    count: target => pending.get(target)?.length || 0,
    send(target, type, payload) {
      if (size >= 100) throw new Error('本会话已有 100 条待消费消息，请先消费一批');
      const rows = pending.get(target) || [];
      const { key, value, headers, tag } = payload;
      const id = String(sequence++);
      rows.push({
        ...(type === 'rabbitmq' ? { id: key || id } : { key, offset: id }),
        time: Date.now(), bytes: new TextEncoder().encode(value).length, value, headers, tag
      });
      pending.set(target, rows);
      size++;
    },
    peek(target, limit) {
      return (pending.get(target) || []).slice(0, limit);
    },
    consume(target, limit) {
      const rows = pending.get(target) || [];
      const batch = rows.splice(0, limit);
      size -= batch.length;
      if (!rows.length) pending.delete(target);
      return batch;
    }
  };
}

export function messageKind(row) {
  if (row.truncated || row.binary) return 'preview';
  if (/^\s*[\[{]/.test(row.value)) {
    try { parse(row.value); return 'json'; } catch { /* 仍可作为普通文本读取 */ }
  }
  return 'text';
}

export function filterMessages(records, query, kind) {
  const needle = query.trim().toLowerCase();
  return records.filter(row => (!kind || row.kind === kind) && (!needle ||
    [row.key, row.id, row.value, row.tag, row.offset, JSON.stringify(row.headers)]
      .some(value => String(value ?? '').toLowerCase().includes(needle))));
}

// 消息位点来自 int64 字符串，不能经由 Number 计算下一批。
export function nextKafkaOffset(records) {
  const last = records.at(-1)?.offset;
  if (typeof last !== 'string' || !/^\d+$/.test(last)) return '';
  const next = BigInt(last) + 1n;
  return next <= 9223372036854775807n ? String(next) : '';
}

export function partitionHealth(partition) {
  if (partition.leader == null || partition.leader < 0) return '无 Leader';
  if (!partition.replicas?.length || !Array.isArray(partition.isr)) return '暂无同步信息';
  return partition.replicas.every(id => partition.isr.includes(id)) ? '同步正常' : '副本未同步';
}
