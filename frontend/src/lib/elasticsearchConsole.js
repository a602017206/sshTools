import { buildElasticsearchDevToolsQuery } from './nativeDatabaseOperations.js';
import { prettyJson } from './elasticsearchTemplates.js';
import { esHint, esPaths } from './operationSeries.js';

const methods = ['GET','POST','PUT','HEAD'];
const header = /^([A-Za-z]+)[ \t]+(\S+)$/;
export const maxRequests = 30;

// 仅在行首识别请求头。保留 UTF-16 偏移，选区和光标可直接使用编辑器坐标。
export function scanRequests(text) {
  const blocks = [];
  let offset = 0;
  let line = 0;
  for (const raw of text.split('\n')) {
    line++;
    const code = raw.trim();
    const start = offset;
    offset += raw.length + 1;
    if (!code || code.startsWith('#') || code.startsWith('//')) continue;
    const match = header.exec(code);
    const to = start + raw.trimEnd().length;
    if (match || methods.includes(code.toUpperCase()) || !blocks.length) {
      const method = match?.[1].toUpperCase() || (methods.includes(code.toUpperCase()) ? code.toUpperCase() : '');
      const target = match?.[2] || '';
      const path = target && !target.startsWith('/') ? '/' + target : target;
      blocks.push({ line, lineStart:start, from:start + raw.indexOf(code), to, lineEnd:start+raw.length, method, path });
    } else {
      const block = blocks.at(-1);
      block.bodyFrom ??= start;
      block.bodyLine ??= line;
      block.to = to;
      block.lineEnd = start + raw.length;
    }
  }
  return blocks;
}

export function currentRequest(blocks, pos) {
  return blocks.find(b => b.lineStart <= pos && pos <= b.lineEnd);
}

export function requestText({ method, path, body }) {
  return method + ' ' + path + (body ? '\n' + body : '');
}

// 只把标准搜索端点的 POST 当作查询，避免将 _doc/_search 等文档写入误判为只读。
export function needsConfirmation({method,path}) {
  return method === 'PUT' || (method === 'POST' && !/^\/(?:[^/?]+\/)?_search(?:\?|$)/.test(path));
}

export function prepareRequests(text, range = {}, current = false) {
  let blocks = scanRequests(text);
  if (current) {
    const block = currentRequest(blocks,range.head);
    if (!block) throw new Error('请将光标放在请求头或请求体内');
    blocks = [block];
  } else if (range.from < range.to) {
    blocks = blocks.filter(b => b.from < range.to && b.to > range.from);
    if (blocks.some(b => b.from < range.from || b.to > range.to)) {
      throw new Error('请选中完整请求，包括方法、路径和对应的 JSON 请求体');
    }
  }
  if (!blocks.length) throw new Error('没有可执行的请求，请先输入方法和路径');
  if (blocks.length > maxRequests) throw new Error('每批最多执行 ' + maxRequests + ' 条，请缩小选区');
  return blocks.map(block => {
    const {method,path,line,bodyFrom,bodyLine,to} = block;
    if (!methods.includes(method) || !path) {
      throw new Error(`第 ${line} 行需要 GET、POST、PUT 或 HEAD 及请求路径`);
    }
    if (path.startsWith('//') || path.includes('://') || path.includes('..')) {
      throw new Error(`第 ${line} 行请使用集群内路径`);
    }
    const body = bodyFrom == null ? '' : text.slice(bodyFrom,to).trim();
    try {
      const query = buildElasticsearchDevToolsQuery(method,path,body);
      return {...block, title:method + ' ' + path, body, query};
    } catch (e) {
      throw new Error(`第 ${bodyLine} 行开始的请求体不是有效 JSON（${method} ${path}） · ${e.message}`);
    }
  });
}

export function formatRequests(text, range) {
  return prepareRequests(text,range).map(({from,to,method,path,body}) => ({
    from,to,insert:requestText({method,path,body:body && prettyJson(body)})
  }));
}

const dsl = {
  query:'查询条件', match_all:'全部文档', match:'全文匹配', multi_match:'多字段匹配', term:'精确匹配',
  terms:'多个值', bool:'布尔查询', filter:'过滤条件', must:'必须匹配', should:'可选条件',
  must_not:'排除条件', minimum_should_match:'最少匹配数', range:'范围', gt:'大于', gte:'大于等于',
  lt:'小于', lte:'小于等于', exists:'字段存在', field:'字段名', fields:'返回字段', prefix:'前缀匹配',
  wildcard:'通配符', match_phrase:'短语匹配', nested:'嵌套查询', aggs:'聚合', avg:'平均值', sum:'求和',
  date_histogram:'日期直方图', size:'返回条数', from:'起始位置', sort:'排序', order:'排序方向',
  _source:'原始文档字段', track_total_hits:'统计命中总数', highlight:'高亮', timeout:'超时时间'
};
const params = ['pretty','filter_path','human','size','from','q','sort','_source','track_total_hits','timeout','format'];

function inObject(prefix) {
  const stack = [];
  for (const [token] of prefix.matchAll(/"(?:\\.|[^"\\])*"|[{}[\]]/g)) {
    if (token === '{' || token === '[') stack.push(token);
    else if (token === '}' || token === ']') stack.pop();
  }
  return stack.at(-1) === '{';
}

export async function requestSuggestions(text, pos, explicit, resources, loadFields) {
  const before = text.slice(text.lastIndexOf('\n',pos-1)+1,pos);
  const line = before.trimStart();
  if (line.startsWith('#') || line.startsWith('//')) return null;
  const prefixText = text.slice(0,pos);
  const inBody = /[{\[,:]$/.test(prefixText.slice(0,pos-line.length).trimEnd());
  if (/^[a-z]*$/i.test(line) && (line || explicit) && !inBody) {
    return {from:pos-line.length,options:methods.map(label => ({
      label,type:'keyword',apply:label + ' ',detail:({GET:'读取',POST:'提交',PUT:'写入',HEAD:'检查状态'})[label]
    }))};
  }
  const target = /^(GET|POST|PUT|HEAD)\s+(\S*)$/i.exec(line);
  if (target) {
    const path = target[2];
    if (path.includes('?')) {
      const key = path.split(/[?&]/).at(-1);
      if (key.includes('=')) return null;
      return {from:pos-key.length,options:params.map(label => ({label,apply:label+'=',type:'property'}))};
    }
    return {from:pos-path.length,options:esPaths(resources).map(label => ({
      label,type:'namespace',info:esHint(target[1].toUpperCase(),label)
    }))};
  }

  const fragment = /(?:^|[{\[,:])\s*("?)([\p{L}\p{N}_.@*-]*)$/u.exec(before);
  if (!fragment || (!explicit && !fragment[1] && !fragment[2])) return null;
  const block = scanRequests(prefixText).at(-1);
  if (!block?.path) return null;
  const index = block.path.split(/[/?]/)[1];
  const fields = resources.some(r=>r.name === index) ? await loadFields(index) : [];
  const from = pos - fragment[2].length;
  const startsQuoted = Boolean(fragment[1]);
  const end = text[pos] === '"' ? pos+1 : pos;
  const prefix = text.slice(block.from,from - Number(startsQuoted)).trimEnd();
  // 逗号后可能是数组元素（如 _source），只在对象属性后插入冒号。
  const isKey = prefix.endsWith('{') || (prefix.endsWith(',') && inObject(prefix));
  const colon = isKey && !/^\s*:/.test(text.slice(end)) ? ': ' : '';
  const options = [];
  function add(label,detail,type) {
    const literal = JSON.stringify(label);
    options.push({label,detail,type,apply:literal.slice(Number(startsQuoted)) + colon});
  }
  if (isKey) for (const [name,detail] of Object.entries(dsl)) add(name,detail,'property');
  for (const field of fields) add(field.name,field.type,'variable');
  if (!isKey && !startsQuoted) {
    for (const label of ['true','false','null']) options.push({label,type:'constant'});
  }
  return options.length ? {from,to:end,options} : null;
}
