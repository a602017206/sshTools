<script>
  import { paneSize } from '../../stores.js';
  import { resizePane } from '../../lib/paneResize.js';

  export let layoutKey;
  export let label;
  export let height;
  export let min = 108;

  export let reserve = 0;

  let viewportHeight = window.innerHeight;
  let body;
  let actualHeight;
  // 窗口变矮时只限制显示和拖动范围，不改写已保存的高度。
  $: size = paneSize(layoutKey, null, min, 1200);
  $: max = Math.max(min, Math.min(1200, Math.floor(viewportHeight * 0.6), viewportHeight - reserve));
  const measure = () => body.getBoundingClientRect().height;
</script>

<svelte:window bind:innerHeight={viewportHeight} />

<div class="editor-pane">
  <div class="editor-body" bind:this={body} bind:clientHeight={actualHeight}
    style:height={$size === null ? height : $size + 'px'} style:min-height={min + 'px'} style:max-height={max + 'px'}>
    <slot />
  </div>
  <!-- 分隔条可通过方向键调整，Home 和 Enter 复位。 -->
  <!-- svelte-ignore a11y-no-noninteractive-tabindex -->
  <div class="ops-split-handle" role="separator" tabindex="0" aria-orientation="horizontal"
    aria-label={'调整' + label + '高度'} aria-valuenow={actualHeight} aria-valuemin={min} aria-valuemax={max}
    title="拖动调整高度，双击恢复默认"
    use:resizePane={{axis:'y', value:$size, measure, min, max, reset:null, set:size.set}}></div>
</div>

<style>
  .editor-pane { min-width: 0; flex: none; }
  .editor-body { min-width: 0; }
  .ops-split-handle { height: 8px; }
</style>
