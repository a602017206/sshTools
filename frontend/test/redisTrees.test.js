import test from 'node:test';
import assert from 'node:assert/strict';
import { buildKeyTree, visibleKeyRows, keyTypeCounts } from '../src/lib/redisBrowser.js';
import { jsonTree, jsonRows, jsonEditValue, patchJson } from '../src/lib/redisJsonTree.js';
import { buildRedisSavePayload, canSaveRedisEditor, createRedisEditorState } from '../src/lib/nativeDatabaseOperations.js';

const names = rows => rows.filter(row => row.key).map(row => row.key.name);
const keys = ['a', 'a:', 'a::z', 'a:child', 'a:n:1', 'b:foo', ':bar', ' x\t/y '].map(name => ({ name }));

test('键树允许同名目录和叶子、空段、同时展开多个目录，保持原键名', () => {
  const tree = buildKeyTree(keys, '', '', ':');
  const partial = visibleKeyRows(tree, new Set(['a:', 'b:']));
  assert.deepEqual(names(partial), ['a:child', 'b:foo', 'a', 'a:', ' x\t/y ']);
  assert.equal(partial.find(row => row.path === 'a:').count, 3);
  const all = visibleKeyRows(tree, new Set(tree.paths));
  assert.deepEqual(names(all).sort(), keys.map(key => key.name).sort());
  assert.equal(new Set(all.map(row => row.id)).size, all.length);
  assert.deepEqual(buildKeyTree(keys, '', '', '/').paths, [' x\t/']);
  assert.equal(buildKeyTree(keys, '', '', '').root.leaves.length, keys.length);
  const deep = [{ name: 'x.'.repeat(120) + 'end' }];
  const nested = buildKeyTree(deep, '', '', '.');
  assert.equal(nested.paths.length, 64);
  assert.deepEqual(names(visibleKeyRows(nested, new Set(), true)), [deep[0].name]);
});

test('类型和名称组合过滤，仅显示匹配路径，JSON 字符串仍为 string', () => {
  const data = [{ name:'user:one', keyType:'String' }, { name:'user:two', keyType:'ReJSON-RL' },
    { name:'admin:one', keyType:'json' }, { name:'old' }];
  assert.deepEqual(Object.fromEntries(keyTypeCounts(data)), { string:1, json:2, unknown:1 });
  const tree = buildKeyTree(data, 'USER', 'json', ':');
  assert.deepEqual(tree.paths, ['user:']);
  assert.deepEqual(names(visibleKeyRows(tree, new Set(), true)), ['user:two']);
  assert.equal(buildKeyTree(data, 'user', 'hash', ':').root.count, 0);
  assert.equal(buildKeyTree([], '', '', ':').root.count, 0);
});

test('节点编辑和改名保留其它字段的原始大整数、小数、格式和转义', () => {
  const source = String.raw`{ "id":9223372036854775807,"price":1.2300000000000000003e-20, "😀\n": {"__proto__":"a\"b"} }`;
  const tree = jsonTree(source);
  const target = tree.children[2].children[0];
  assert.equal(jsonEditValue(source, target), 'a"b');
  assert.equal(jsonRows(tree, node => node.depth < 1).length, 4);
  const result = patchJson(source, target, { action:'edit', key:'"name', type:'string', value:'张\n三' });
  assert.equal(result, source.replace(String.raw`"__proto__":"a\"b"`, String.raw`"\"name": "张\n三"`));
  assert.equal(jsonTree(result).children[2].children[0].key, '"name');
});

test('对象和数组支持新增、修改类型及删除首尾和中间节点', () => {
  for (const source of ['[1, 2, 3]', '{ "a":1 , "b":2 , "c":3 }']) {
    for (const [i, child] of jsonTree(source).children.entries()) {
      const result = patchJson(source, child, { action:'remove' });
      assert.deepEqual(Object.values(JSON.parse(result)), [1, 2, 3].filter((_, index) => i !== index));
    }
  }
  let source = patchJson('{}', jsonTree('{}'), { action:'add', key:'items', type:'array', value:'[]' });
  for (const [type, value] of [['boolean','false'], ['number','-1.2e3'], ['object','{"x":1}'], ['null','']]) {
    source = patchJson(source, jsonTree(source).children[0], { action:'add', type, value });
  }
  assert.deepEqual(JSON.parse(source), {items:[false, -1200, {x:1}, null]});
  source = patchJson(source, jsonTree(source).children[0], { action:'remove' });
  assert.deepEqual(JSON.parse(source), {});
  assert.equal(patchJson(source, jsonTree(source), { action:'edit', type:'boolean', value:'true' }), 'true');
});

test('拒绝重复字段、非法数字、类型不符及过深的树', () => {
  assert.throws(() => jsonTree('{"a":0,"\\u0061":1}'), /重复/);
  assert.throws(() => jsonTree('['.repeat(66) + ']'.repeat(66)), /太深/);
  assert.throws(() => jsonTree('[0' + ',0'.repeat(5000) + ']'), /过多/);
  const source = '{"a":0,"b":2}';
  const root = jsonTree(source);
  const change = (key, value) => patchJson(source, root.children[0], { action:'edit', type:'number', key, value });
  assert.throws(() => change('b','1'), /已有/);
  assert.throws(() => change('a','01'), /数字/);
  assert.throws(() => change('a','true'), /类型/);
  assert.throws(() => patchJson(source, root, { action:'remove' }), /根节点/);
});

test('区分原生 JSON 和 String 写入，保留过期时间，拒绝截断和非法 JSON', () => {
  const value = '{"n":9223372036854775807}';
  const state = createRedisEditorState(JSON.stringify({ type:'string', value, ttlSeconds:30 }));
  const payload = (editor, ttl) => JSON.parse(buildRedisSavePayload(editor, ttl));
  assert.deepEqual(payload(state, '30'), {type:'string', value, existing:true, keepTTL:true});
  assert.equal(payload({...state, ttlSeconds:0}, '0').keepTTL, true);
  assert.deepEqual(payload(state, '60'), {type:'string', value, existing:true, ttlSeconds:60});
  assert.deepEqual(payload(state, ''), {type:'string', value, existing:true});
  const native = {...state, type:'json'};
  assert.deepEqual(payload(native, '30'), {type:'json', value});
  assert.equal(canSaveRedisEditor(native), true);
  assert.equal(canSaveRedisEditor({...native, value:'{'}), false);
  assert.equal(canSaveRedisEditor({...native, truncated:true}), false);
});
