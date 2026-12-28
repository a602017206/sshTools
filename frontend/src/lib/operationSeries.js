// 每项完成即更新视图。取消只阻止发起下一个请求。
export async function runSeries(items, execute, update, stopped) {
  const rows = items.map(item => ({ item, state:'waiting', text:'' }));
  const publish = () => update([...rows]);
  for (const row of rows) {
    if (stopped()) break;
    row.state = 'running';
    publish();
    const started = performance.now();
    try {
      row.text = await execute(row.item);
      row.state = 'success';
    } catch (error) {
      row.text = String(error?.message || error || '未知错误');
      row.state = 'error';
    }
    row.ms = Math.round(performance.now() - started);
    publish();
  }
  for (const row of rows) if (row.state === 'waiting') row.state = 'skipped';
  publish();
  return rows;
}

const esRoutes = {
  '_search':'查询文档，可在请求体中填写 query、sort 和 aggs',
  '_mapping':'查看字段映射及数据类型',
  '_stats':'查看索引统计和存储占用',
  '_refresh':'刷新索引，使近期写入可供搜索',
  '_cluster/health':'查看集群健康、节点和分片状态',
  '_cluster/stats':'查看集群资源及索引统计',
  '_cat/indices?format=json':'列出索引、文档数和容量',
  '_nodes':'查看节点信息',
  '_index_template':'列出索引模板'
};

export function esPaths(resources) {
  return [...Object.keys(esRoutes).map(path => '/' + path),
    ...resources.flatMap(({name}) => ['_search','_mapping','_stats','_refresh'].map(path => '/' + name + '/' + path))];
}

export function esHint(method, path) {
  if (method === 'HEAD') return '检查资源是否存在，响应只包含状态';
  if (method === 'PUT' || /\/_update\//.test(path)) return '请求可能修改集群数据，请核对路径和请求体';
  return esRoutes[path.replace(/^\//,'')] || esRoutes[path.split('?')[0].split('/').at(-1)] || '使用以 / 开头的集群内路径';
}
