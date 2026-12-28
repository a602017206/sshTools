import { jsonLanguage } from '@codemirror/lang-json';

// 记录源码范围，只替换本次编辑的片段。数字不从浮点数反向序列化。
export function jsonTree(source) {
  if (source.length > 256 * 1024) throw new Error('内容较长，请在原文中编辑');
  JSON.parse(source);
  let count = 0;
  function visit(syntax, parent, key, property) {
    const depth = parent ? parent.depth + 1 : 0;
    if (++count > 5000 || depth > 64) throw new Error('节点过多或嵌套太深，请在原文中编辑');
    const type = ['True', 'False'].includes(syntax.name) ? 'boolean' : syntax.name.toLowerCase();
    const index = parent?.children.length ?? 0;
    const node = {
      key, parent, depth, type, index, id: parent ? parent.id + '.' + index : '$',
      start: property?.from ?? syntax.from, from: syntax.from, to: syntax.to
    };
    if (type === 'object' || type === 'array') {
      node.children = [];
      const seen = new Set();
      for (let child = syntax.firstChild; child; child = child.nextSibling) {
        if (['{', '}', '[', ']', ','].includes(child.name)) continue;
        if (type === 'object') {
          const name = JSON.parse(source.slice(child.firstChild.from, child.firstChild.to));
          if (seen.has(name)) throw new Error('存在重复字段，请在原文中修正');
          seen.add(name);
          node.children.push(visit(child.lastChild, node, name, child));
        } else node.children.push(visit(child, node, node.children.length));
      }
    } else if (!['string', 'boolean', 'number', 'null'].includes(type)) {
      throw new Error('无法解析此节点');
    }
    return node;
  }
  return visit(jsonLanguage.parser.parse(source).topNode.firstChild, null, '$');
}

export function jsonRows(root, isOpen) {
  const rows = [];
  function add(node) {
    rows.push(node);
    if (node.children && isOpen(node)) node.children.forEach(add);
  }
  add(root);
  return rows;
}

export function jsonEditValue(source, node) {
  const raw = source.slice(node.from, node.to);
  return node.type === 'string' ? JSON.parse(raw) : raw;
}

function encode(type, value) {
  if (type === 'string') return JSON.stringify(value);
  if (type === 'null') return 'null';
  const text = value.trim();
  let parsed;
  try { parsed = jsonTree(text); } catch {
    throw new Error(type === 'number' ? '请输入合法的 JSON 数字' : '请输入合法的 JSON 值，字段名不能重复');
  }
  if (parsed.type !== type) throw new Error('输入的值与所选类型不符');
  return text;
}

export function patchJson(source, node, { action, key, type, value }) {
  const replace = (from, to, text) => source.slice(0, from) + text + source.slice(to);
  if (action === 'remove') {
    if (!node.parent) throw new Error('不能删除根节点');
    const siblings = node.parent.children;
    const previous = siblings[node.index - 1];
    if (previous) return replace(previous.to, node.to, '');
    return replace(node.start, siblings[1]?.start ?? node.to, '');
  }
  const adding = action === 'add';
  const parent = adding ? node : node.parent;
  if (adding && !parent.children) throw new Error('只能向对象或数组添加内容');
  let text = encode(type, value);
  if (parent?.type === 'object') {
    if (parent.children.some(item => (adding || item !== node) && item.key === key)) {
      throw new Error('同一对象中已有该字段');
    }
    if (!adding && key === node.key) return replace(node.from, node.to, text);
    text = JSON.stringify(key) + ': ' + text;
  }
  if (!adding) return replace(node.start, node.to, text);
  const last = parent.children.at(-1);
  const at = last ? last.to : parent.from + 1;
  return replace(at, at, (last ? ', ' : '') + text);
}
