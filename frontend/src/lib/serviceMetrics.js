/** 管理页只读指标定义。字段由产品接口提供，缺失项统一显示为空，不推断业务状态。 */
export const metricViews = {
  queues: {
    title: '队列监控', filter: '仅看积压或异常', sort: 'messages_ready', target: 'name',
    columns: { name:'队列', type:'类型', state:'状态', messages:'总数', messages_ready:'待投递',
      messages_unacknowledged:'待确认', consumers:'消费者', node:'节点' },
    attention: row => row.messages_ready > 0 || row.messages_unacknowledged > 0 ||
      (row.messages > 0 && row.consumers === 0) || (!!row.state && row.state !== 'running')
  },
  aliases: {
    title: '索引别名', filter: '仅写入别名', sort: 'alias', target: 'index',
    path: '/_cat/aliases?format=json&h=alias,index,filter,routing.index,routing.search,is_write_index',
    columns: { alias:'别名', index:'索引', filter:'过滤器', 'routing.index':'写入路由', 'routing.search':'查询路由', is_write_index:'写入索引' },
    attention: row => String(row.is_write_index) === 'true'
  },
  pools: {
    title: '线程池', filter: '有排队或累计拒绝', sort: 'queue',
    path: '/_cat/thread_pool?format=json&h=node_name,name,active,queue,rejected,completed',
    columns: { node_name:'节点', name:'线程池', active:'活跃', queue:'排队', rejected:'累计拒绝', completed:'累计完成' },
    attention: row => Number(row.queue) > 0 || Number(row.rejected) > 0
  }
};

/** 表格排序保持原始快照不变，数字字符串按数值次序排，未知值始终置后。 */
export function metricRows(view, rows, query, attentionOnly, sort, descending) {
  const needle = query.trim().toLowerCase();
  const collator = new Intl.Collator('zh-CN', { numeric:true });
  return rows.filter(row => (!attentionOnly || view.attention(row)) &&
    Object.keys(view.columns).some(key => String(row[key] ?? '').toLowerCase().includes(needle))
  ).sort((a,b) => {
    if (a[sort] == null || b[sort] == null) return Number(a[sort] == null) - Number(b[sort] == null);
    return collator.compare(a[sort], b[sort]) * (descending ? -1 : 1);
  });
}
