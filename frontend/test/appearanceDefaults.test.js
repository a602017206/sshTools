import assert from 'node:assert/strict';
import test from 'node:test';

import { applyAppearanceSettings, applyWorkspaceGlass, workspaceGlassSettings, getDefaultAppSettings, WORKSPACE_STYLES } from '../src/settings/appearance.js';

test('getDefaultAppSettings includes session log and command suggest defaults', () => {
  const settings = getDefaultAppSettings();
  assert.equal(settings.session_log_enabled, true);
  assert.equal(settings.session_log_retention_days, 30);
  assert.equal(settings.session_log_redact_enabled, true);
  assert.equal(settings.command_suggest_enabled, true);
  assert.equal(settings.command_suggest_limit, 8);
  assert.equal(settings.command_suggest_tab_accept, false);
  assert.equal(settings.asset_wall_enabled, true);
  assert.equal(settings.asset_wall_probe_interval_seconds, 15);
  assert.equal(settings.asset_wall_metrics_enabled, true);
});

test('工作台风格与动效独立，切换不影响终端、强调色和图片', (t) => {
  const props = new Map();
  const root = {
    dataset: {},
    style: {
      setProperty: (key, value) => props.set(key, value),
      removeProperty: key => props.delete(key)
    }
  };
  globalThis.document = { documentElement: root };
  globalThis.window = { dispatchEvent() {} };
  t.after(() => {
    delete globalThis.document;
    delete globalThis.window;
  });
  const defaults = getDefaultAppSettings();
  assert.equal(defaults.workspace_style, 'classic');
  assert.equal(defaults.ambient_effects, false);
  applyAppearanceSettings(defaults);
  assert.equal(props.get('--terminal-transparency'), '24%');
  assert.equal(props.get('--terminal-filter'), 'blur(8px)');
  assert.equal(props.get('--panel-transparency'), '16%');
  assert.equal(props.get('--panel-filter'), 'blur(10px)');
  applyWorkspaceGlass({ terminal_transparency: 0, panel_transparency: 100, panel_blur: 0 });
  assert.equal(props.get('--terminal-transparency'), '0%');
  assert.equal(props.get('--terminal-filter'), 'none');
  assert.equal(props.get('--panel-transparency'), '100%');
  assert.equal(props.get('--panel-filter'), 'none');
  const accent = props.get('--accent-primary');
  const terminal = props.get('--ops-terminal-bg');
  for (const { id } of WORKSPACE_STYLES) {
    applyAppearanceSettings({
      ...defaults, workspace_style: id, ambient_effects: true,
      background_image_enabled: true, background_image_data_url: 'data:image/png;base64,AA=='
    });
    assert.equal(root.dataset.workspaceStyle, id);
    assert.equal(root.dataset.ambientEffects, 'true');
    assert.equal(root.dataset.bgImage, 'true');
    assert.equal(props.get('--accent-primary'), accent);
    assert.equal(props.get('--ops-terminal-bg'), terminal);
    applyAppearanceSettings({ ...defaults, workspace_style: id });
    assert.equal(root.dataset.workspaceStyle, id);
    assert.equal(root.dataset.ambientEffects, 'false');
    assert.equal(root.dataset.bgImage, undefined);
  }
  for (const workspace_style of [undefined, '', 'unknown']) {
    applyAppearanceSettings({ workspace_style, ambient_effects: 'false' });
    assert.equal(root.dataset.workspaceStyle, 'classic');
    assert.equal(root.dataset.ambientEffects, 'false');
  }
});

test('工作区透明度与模糊独立限幅，缺失或异常字段使用默认值', () => {
  assert.deepEqual(workspaceGlassSettings({
    terminal_transparency: 101, terminal_blur: -5, panel_transparency: null, panel_blur: 64
  }), {
    terminal_transparency: 100, terminal_blur: 0, panel_transparency: 16, panel_blur: 32
  });
  assert.deepEqual(workspaceGlassSettings({ terminal_blur: NaN }), workspaceGlassSettings());
});
