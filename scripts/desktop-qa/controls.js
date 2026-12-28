const log = (s) => window.runtime.EventsEmit('qa-log', String(s));
const sleep = (ms) => ms > 1000 ? sleep(1000).then(() => sleep(ms - 1000)) :
  new Promise((resolve) => {
    window.runtime.EventsOnce('qa-wake', resolve);
    window.runtime.EventsEmit('qa-wait', ms);
  });
const all = (sel, root = document) =>
  [...root.querySelectorAll(sel)].filter(
    (el) =>
      !el.closest('.terminal-wrapper.inactive') &&
      el.getClientRects().length &&
      getComputedStyle(el).visibility !== 'hidden'
  );
const one = (sel, text, root) =>
  all(sel, root).find(
    (el) =>
      text === undefined ||
      (typeof text === 'string' ? el.innerText.trim() === text : text.test(el.innerText.trim()))
  );
const body = () =>
  (
    [...document.querySelectorAll('.terminal-wrapper.active,.ops-dialog-root,.database-sidebar-tree')]
      .map((el) => el.innerText)
      .join(' ') || document.body.innerText
  ).replace(/\s+/g, ' ');
const check = (ok, label) => {
  if (!ok) throw Error(label + ' | ' + body().slice(-650));
};
async function wait(fn, label, timeout = 5500) {
  const start = Date.now();
  do {
    const result = fn();
    if (result) return result;
    await sleep(60);
  } while (Date.now() - start < timeout);
  check(false, label);
}
async function get(sel, text, root) {
  return wait(() => one(sel, text, root), sel + ' ' + (text || ''));
}
async function click(el, type = 'click') {
  check(!el.disabled, '控件不可用 ' + el.innerText);
  el.scrollIntoView({ block: 'nearest' });
  if (type === 'click') el.click();
  else
    el.dispatchEvent(
      new MouseEvent(type, {
        bubbles: true,
        cancelable: true,
        button: type === 'contextmenu' ? 2 : 0,
        clientX: 170,
        clientY: 300
      })
    );
  await sleep(85);
}
async function btn(text, root) {
  const el = await get('button', text, root);
  await wait(() => !el.disabled, '按钮禁用 ' + text);
  await click(el);
}
async function fill(sel, v) {
  const el = typeof sel === 'string' ? await get(sel) : sel;
  el.focus();
  el.value = String(v);
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
  await sleep(45);
}
