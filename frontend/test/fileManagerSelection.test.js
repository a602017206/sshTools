import test from 'node:test';
import assert from 'node:assert/strict';
import { selectFile, selectAllFiles, selectionForContextMenu, reconcileSelection, downloadSelectedFiles } from '../src/lib/fileManagerSelection.js';

const files = [{ path: '/', is_parent: true, is_dir: true }, { path: '/dir', is_dir: true }, { path: '/a' }, { path: '/b' }, { path: '/c' }];
const paths = (set) => [...set];

test('ordinary click replaces selection; parent is never selected', () => {
  assert.deepEqual(paths(selectFile(files, new Set(['/b']), files[2]).selected), ['/a']);
  assert.deepEqual(paths(selectFile(files, new Set(['/b']), files[0]).selected), ['/b']);
});
test('Ctrl, Cmd and checkbox toggle without mutating the input', () => {
  for (const options of [{ ctrlKey: true }, { metaKey: true }, { toggle: true }]) {
    const initial = new Set(['/a']);
    assert.deepEqual(paths(selectFile(files, initial, files[3], options).selected), ['/a', '/b']);
    assert.deepEqual(paths(selectFile(files, initial, files[2], options).selected), []);
    assert.deepEqual(paths(initial), ['/a']);
  }
});
test('Shift selects in display order, keeps anchor, and supports additive ranges', () => {
  const result = selectFile(files, new Set(['/a']), files[4], { shiftKey: true }, '/a');
  assert.deepEqual(paths(result.selected), ['/a', '/b', '/c']);
  assert.equal(result.anchor, '/a');
  assert.deepEqual(paths(selectFile(files, new Set(['/c']), files[1], { shiftKey: true }, '/b').selected), ['/dir', '/a', '/b']);
  assert.deepEqual(paths(selectFile(files, new Set(['/dir']), files[4], { shiftKey: true, ctrlKey: true }, '/b').selected), ['/dir', '/b', '/c']);
  assert.deepEqual(paths(selectFile(files, new Set(['/a']), files[4], { shiftKey: true }, '/missing').selected), ['/c']);
});
test('select all excludes parent; refresh prunes stale paths; context preserves selected rows', () => {
  assert.deepEqual(paths(selectAllFiles(files)), ['/dir', '/a', '/b', '/c']);
  const selected = new Set(['/a', '/b']);
  assert.deepEqual(paths(selectionForContextMenu(selected, files[2])), ['/a', '/b']);
  assert.deepEqual(paths(selectionForContextMenu(selected, files[4])), ['/c']);
  assert.deepEqual(paths(selectionForContextMenu(selected, null)), []);
  assert.deepEqual(paths(reconcileSelection(files, new Set(['/a', '/gone', '/']))), ['/a']);
});
test('batch download snapshots ordinary files, prompts once and subscribes to every task', async () => {
  const calls = [];
  const selected = new Set(['/dir', '/a', '/b', '/gone', '/']);
  await downloadSelectedFiles({ files, selected, sessionId: 's1', selectDirectory: async () => { calls.push('prompt'); selected.clear(); return '/local'; }, download: async (...args) => { calls.push(args); return ['t1', 't2']; }, subscribe: (id) => calls.push(id) });
  assert.deepEqual(calls, ['prompt', ['s1', ['/a', '/b'], '/local'], 't1', 't2']);
});
test('empty, directory-only and cancelled download do not enqueue transfers', async () => {
  let prompts = 0;
  const options = { files, sessionId: 's', selectDirectory: async () => { prompts++; return ''; }, download: () => assert.fail('must not enqueue'), subscribe: () => assert.fail('must not subscribe') };
  await downloadSelectedFiles({ ...options, selected: new Set(['/dir']) });
  await downloadSelectedFiles({ ...options, selected: new Set() });
  assert.equal(prompts, 0);
  await downloadSelectedFiles({ ...options, selected: new Set(['/a']) });
  assert.equal(prompts, 1);
});
test('download errors propagate for UI reporting', async () => {
  await assert.rejects(downloadSelectedFiles({ files, selected: new Set(['/a']), sessionId: 's', selectDirectory: async () => '/local', download: async () => { throw new Error('transfer failed'); }, subscribe() {} }), /transfer failed/);
});
