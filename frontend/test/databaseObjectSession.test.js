import test from 'node:test';
import assert from 'node:assert/strict';
import { objectSchema, withObjectSession } from '../src/lib/databaseObjectSession.js';

for (const db_type of ['postgresql', 'kingbase', 'opengauss']) {
  const asset = { metadata: { db_type, database: 'parent' } };
  test(db_type + ' 对象浏览限定模式，跨库读写校验并释放会话', async () => {
    assert.equal(objectSchema(db_type, ''), 'public');
    assert.equal(objectSchema(db_type, 'qa_a'), 'qa_a');
    const calls = [];
    const api = {
      async OpenDatabaseQuerySession(...args) {
        calls.push(args);
        return 'other-id';
      },
      async CloseDatabase(id) {
        calls.push(id);
      }
    };
    await withObjectSession(api, asset, 'main', 'parent', 'public', (id) => assert.equal(id, 'main'));
    await assert.rejects(
      withObjectSession(api, asset, 'main', 'other', 'qa_a', (id) => {
        calls.push(id);
        throw Error('保存失败');
      }),
      /保存失败/
    );
    assert.deepEqual(calls, [['main', 'other', 'qa_a'], 'other-id', 'other-id']);
    api.OpenDatabaseQuerySession = async () => '';
    await assert.rejects(
      withObjectSession(api, asset, 'main', 'other', 'public', () => assert.fail()),
      /独立数据库会话/
    );
  });
}
