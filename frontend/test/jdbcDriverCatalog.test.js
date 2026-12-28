import test from 'node:test';
import assert from 'node:assert/strict';
import { filterDrivers, visibleDriver } from '../src/lib/jdbcDriverCatalog.js';

const mysql = {id:'mysql', name:'MySQL', installed:true, recommendedVersion:'8.4.0', profiles:[{version:'8.0.33'}]};
const kingbase = {id:'kingbase', name:'人大金仓', category:'domestic', installed:false};
const all = [mysql, kingbase];

test('驱动筛选兼容产品、中文分类、推荐和其他版本', () => {
  for (const search of [' TiDB ', '8.4.0', '8.0.33', '关系型']) {
    assert.deepEqual(filterDrivers(all, search, 'all', 'relational'), [mysql]);
  }
  assert.deepEqual(filterDrivers(all, '金仓', 'missing', 'domestic'), [kingbase]);
  assert.deepEqual(filterDrivers(all, '金仓', 'installed', 'all'), []);
});

test('详情只能指向当前列表可见项，无结果时清空', () => {
  assert.equal(visibleDriver(all, 'kingbase'), kingbase);
  assert.equal(visibleDriver([mysql], 'kingbase'), mysql);
  assert.equal(visibleDriver([], 'mysql'), null);
});
