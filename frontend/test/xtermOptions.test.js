import assert from 'node:assert/strict';
import test from 'node:test';

import { createXtermOptions } from '../src/lib/xtermOptions.js';

test('全屏程序的 LF 不能被折成回车，否则 vim 状态栏会散开', () => {
  const options = createXtermOptions({ fontSize: 14, fontFamily: 'monospace', theme: {} });
  assert.equal(options.convertEol, false);
});

test('终端允许透明背景且保留传入的前景色和 ANSI 色板', () => {
  const theme = { foreground: '#fefefe', background: '#05091400', red: '#cd3131' };
  const options = createXtermOptions({ fontSize: 14, fontFamily: 'monospace', theme });
  assert.equal(options.allowTransparency, true);
  assert.deepEqual(options.theme, theme);
});
