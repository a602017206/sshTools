import { parse, stringify } from 'lossless-json';

export const templateKinds = {
  index_template: '索引模板',
  component_template: '组件模板',
  template: '旧版模板'
};

export function templateList(kind, content) {
  const data = JSON.parse(content);
  const templates = kind === 'template'
    ? Object.entries(data).map(([name, template]) => ({ name, template }))
    : data[kind + 's'] || [];
  return templates.map(item => {
    const body = item[kind] || {};
    const hint = body.index_patterns?.join(', ') || (body.version != null ? 'v' + body.version : '');
    return { name: item.name, hint };
  }).sort((a, b) => a.name.localeCompare(b.name));
}

export function defaultTemplate(kind) {
  const template = { settings: {}, mappings: { properties: {} }, aliases: {} };
  const body = kind === 'component_template' ? { template }
    : kind === 'template' ? { index_patterns: ['example-*'], order: 0, ...template }
    : { index_patterns: ['example-*'], priority: 100, composed_of: [], template };
  return JSON.stringify(body, null, 2);
}

export function inspectTemplate(kind, text) {
  try {
    const data = JSON.parse(text);
    if (!data || typeof data !== 'object' || Array.isArray(data)) throw new Error('定义必须为 JSON 对象');
    if (kind === 'component_template') {
      if ('index_patterns' in data) throw new Error('组件模板不支持 index_patterns，请在索引模板中设置匹配模式');
      if (!data.template || typeof data.template !== 'object' || Array.isArray(data.template)) {
        throw new Error('请填写 template 对象');
      }
    } else if (!Array.isArray(data.index_patterns) || !data.index_patterns.length ||
      data.index_patterns.some(item => typeof item !== 'string' || !item.trim())) {
      throw new Error('请填写 index_patterns 字符串数组');
    }
    return { data };
  } catch (e) { return { error: e.message }; }
}

export function prettyJson(text) {
  return stringify(parse(text), null, 2);
}
