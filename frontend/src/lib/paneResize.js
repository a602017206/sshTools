// 分隔条共享同一手势。只在按下时读取起点，布局重排不会改变拖动基准。
export function resizePane(node, options) {
  const {defaultView:owner,documentElement:root} = node.ownerDocument;
  let drag;
  const measure = () => options.measure?.(node) ?? options.value;
  const direction = () => options.reverse ? -1 : 1;
  const position = event => options.axis === 'y' ? event.clientY : event.clientX;

  function apply(next) {
    const value = Math.max(options.min, Math.min(options.max, next));
    if (Number.isFinite(value) && value !== options.value) options.set(value);
  }

  function start(event) {
    if (options.disabled || drag || !event.isPrimary || event.button !== 0) return;
    event.preventDefault();
    node.setPointerCapture(event.pointerId);
    drag = {id:event.pointerId,start:position(event),value:measure(),scale:options.pixelsPerUnit || 1};
    owner.addEventListener('blur', finish);
  }

  function move(event) {
    if (!drag || drag.id !== event.pointerId) return;
    if (!(event.buttons & 1)) return finish(event);
    const delta = position(event) - drag.start;
    if (!drag.active) {
      if (Math.abs(delta) < 3) return;
      drag.active = true;
      node.dataset.dragging = '';
      root.dataset.paneResize = options.axis || 'x';
    }
    apply(drag.value + direction() * delta / drag.scale);
  }

  function finish(event) {
    if (!drag || (event?.pointerId != null && event.pointerId !== drag.id)) return;
    const {id,active} = drag;
    drag = null;
    owner.removeEventListener('blur',finish);
    if (active) {
      delete node.dataset.dragging;
      delete root.dataset.paneResize;
    }
    if (node.hasPointerCapture(id)) node.releasePointerCapture(id);
  }

  // 复位使用原始默认值，跳过拖动时的容器限制。null 表示恢复 CSS 自动高度。
  function restore() {
    (options.onReset ?? options.set)(options.reset);
  }

  function reset(event) {
    if (options.disabled || event.button !== 0) return;
    event.preventDefault();
    restore();
  }

  function keydown(event) {
    if (options.disabled || drag || event.ctrlKey || event.metaKey || event.altKey) return;
    const keys = options.axis === 'y' ? ['ArrowUp','ArrowDown'] : ['ArrowLeft','ArrowRight'];
    if (event.key === 'Enter' || event.key === 'Home') restore();
    else if (keys.includes(event.key)) {
      const sign = event.key === keys[0] ? -1 : 1;
      apply(measure() + sign * direction() * (event.shiftKey ? 1 : options.step || 10));
    } else return;
    event.preventDefault();
  }

  const handlers = {
    pointerdown:start, pointermove:move, pointerup:finish, pointercancel:finish,
    lostpointercapture:finish, dblclick:reset, keydown
  };
  for (const [name,fn] of Object.entries(handlers)) node.addEventListener(name,fn);
  return {
    update(next) {
      options = next;
      if (next.disabled) finish();
    },
    destroy() {
      finish();
      for (const [name,fn] of Object.entries(handlers)) node.removeEventListener(name,fn);
    }
  };
}
