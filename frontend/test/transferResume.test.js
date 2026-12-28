import { test } from 'node:test';
import assert from 'node:assert/strict';
import { get } from 'svelte/store';
import { uploadStore } from '../src/stores/uploadStore.js';

test('断线时的暂停任务不受迟到进度、历史数量上限和清空历史影响', () => {
  const record = (id, status, resumed_at) => uploadStore.recordProgress({transfer_id:id, status, resumed_at});
  record('upload', 'running');
  record('upload', 'paused');
  record('upload', 'running');
  assert.equal(get(uploadStore).activeTab, 'history');
  for (let n = 1; n <= 55; n++) record(String(n), 'completed');
  assert.equal(get(uploadStore).transfers.length, 51);
  uploadStore.clearCompleted();
  const [item] = get(uploadStore).transfers;
  assert.equal(item.status, 'paused');
  uploadStore.removeTransfer(item.id);
  record('resume', 'running', 8192);
  assert.equal(get(uploadStore).activeTab, 'active');
  record('resume', 'completed', 8192);
  assert.equal(get(uploadStore).transfers[0].resumedAt, 8192);
});
