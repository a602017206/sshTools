<script>
  export let scene = 'classic';
  export let live = false;
  export let selected = false;
</script>

<span class="scene" data-scene={scene} class:live class:animate={live || selected} aria-hidden="true">
  {#if scene === 'alpine'}
    <span class="moon"></span>
    <svg viewBox="0 0 1200 600" preserveAspectRatio="none">
      <path opacity=".28" d="M0 292 90 256 137 271 224 206 269 192 313 219 332 212 401 251 433 246 488 281 545 295 646 339 728 322 776 286 805 280 859 251 871 255 940 213 966 221 996 194 1042 168 1082 188 1115 185 1200 224V600H0Z"/>
      <path opacity=".42" d="M0 210 61 225 93 256 138 264 196 309 229 300 255 305 272 302 328 327 368 335 423 366 476 377 551 415 620 402 703 381 748 379 834 338 888 330 928 312 960 313 1011 278 1038 280 1090 247 1138 235 1200 196V600H0Z"/>
    </svg>
    <span class="mist motion"></span>
    <svg viewBox="0 0 1200 600" preserveAspectRatio="none">
      <path opacity=".68" d="M0 341 110 357 186 388 241 369 279 372 373 343 397 354 410 353 456 370 510 378 580 409 615 415 700 452 750 446 800 436 900 391 940 387 1001 360 1030 369 1098 349 1146 332 1200 325V600H0Z"/>
      <path d="M0 380 76 399 100 420 190 439 239 431 307 444 349 430 453 462 506 465 598 493 689 519 768 503 811 483 870 477 942 452 984 437 1020 435 1072 412 1113 407 1168 370 1200 363V600H0Z"/>
    </svg>
    <span class="valley"></span>
  {:else if scene === 'sunset'}
    <span class="halo motion"></span>
    <span class="sun"></span>
    <svg viewBox="0 0 1200 600" preserveAspectRatio="none">
      <path opacity=".34" d="M0 321Q226 234 482 347T859 337Q1030 251 1200 302V600H0Z"/>
      <path opacity=".53" d="M0 327Q175 400 435 363T870 388T1200 354V600H0Z"/>
      <path opacity=".76" d="M0 365C267 447 359 347 628 436S1007 380 1200 391V600H0Z"/>
      <path d="M0 478Q178 400 441 484T903 500T1200 435V600H0Z"/>
    </svg>
  {:else if scene === 'blueprint'}
    <span class="grid-lines"></span>
    <span class="orbit"></span>
    <span class="scan motion"></span>
  {:else if scene === 'aurora'}
    <span class="stars"></span>
    <span class="ribbon motion"></span>
  {:else}
    <span class="glow motion"></span>
  {/if}
</span>

<style>
  .scene {
    position: absolute;
    inset: 0;
    pointer-events: none;
    overflow: hidden;
    isolation: isolate;
    container-type: size;
  }
  .scene.live { position: absolute; z-index: 0; }
  .scene > * { position: absolute; inset: 0; }
  svg { width: 100%; height: 100%; fill: currentColor; }
  [data-scene=classic]:not(.live) { background: linear-gradient(135deg,#e1e7ef,#f9fbfd); }
  :global(.dark) [data-scene=classic]:not(.live) { background: linear-gradient(135deg,#1e304b,#070e1a); }
  .glow { opacity: 0; background: radial-gradient(ellipse at 76% 24%,var(--accent-glow),transparent 59%); }

  [data-scene=aurora] {
    background: radial-gradient(ellipse at 80% 92%, #aba7ef, transparent 59%),
      linear-gradient(144deg, #809ee3, #c2f1ef 53%, #b6c4f4);
    --aqua: #29e3d5; --iris: #9b76ef;
  }
  :global(.dark) [data-scene=aurora] {
    background: radial-gradient(ellipse at 80% 90%, #372064, transparent 65%),
      linear-gradient(155deg, #080d28, #0d3758 50%, #101031);
    --aqua: #39efc9; --iris: #8762ff;
  }
  .stars {
    background-image: radial-gradient(circle, white .7px, transparent 1px),
      radial-gradient(circle, #ffffffbf .6px, transparent 1.3px),
      radial-gradient(circle, #ffffffad 1px, transparent 1.6px);
    background-size: 83px 121px, 139px 73px, 211px 157px;
    opacity: .65;
  }
  .ribbon {
    inset: -20%;
    transform: rotate(-12deg);
    background:
      radial-gradient(ellipse 60% 62% at 92% 95%, transparent 72%, var(--iris) 94%, transparent 100%),
      radial-gradient(ellipse 73% 66% at 28% -1%, transparent 47%, var(--aqua) 91%, transparent 100%),
      radial-gradient(ellipse 75% 75% at 45% 0%, transparent 50%, var(--iris) 85%, transparent 100%);
    opacity: .72;
  }
  [data-scene=alpine] {
    color: #377069;
    background: linear-gradient(165deg, #8fc4c0, #feefd2 61%, #aecfc0);
    --fog: #f7f8dd;
  }
  :global(.dark) [data-scene=alpine] {
    color: #062324;
    background: linear-gradient(165deg, #0c282d, #73a49b 61%, #477268);
    --fog: #94c4b4;
  }
  .moon, .sun {
    border-radius: 50%;
    width: min(15cqw, 24cqh);
    aspect-ratio: 1;
    inset: 27% auto auto 76%;
    transform: translate(-50%, -50%);
    background: #fff9d9;
    box-shadow: 0 0 7cqw #ffeabeaa;
  }
  .mist {
    inset: 37% -22% 12%;
    background: radial-gradient(ellipse 50% 28% at 58% 48%, var(--fog), transparent),
      radial-gradient(ellipse 35% 13% at 35% 27%, var(--fog), transparent);
    opacity: .69;
  }
  .valley { background: linear-gradient(transparent 75%, var(--fog)); opacity: .24; }

  [data-scene=sunset] {
    color: #90456b;
    background: linear-gradient(175deg,#ef96a3 0%,#ffb182 31%,#ffdb93 48%,#e07580 78%);
  }
  :global(.dark) [data-scene=sunset] {
    color: #2c163b;
    background: linear-gradient(175deg,#2b193e,#a44366 33%,#ff955f 58%,#963567 78%);
  }
  .sun {
    top: 34%;
    left: 79%;
    width: min(23cqw, 36cqh);
    background: linear-gradient(#fffdd0 21%,#ffdd7a 62%,#ff976b);
    --stripes: linear-gradient(#000 48%,transparent 48% 50%,#000 50% 57%,transparent 57% 60%,#000 60% 66%,transparent 66% 70%,#000 70% 76%,transparent 76% 81%,#000 81% 86%,transparent 86% 92%,#000 92%);
    mask-image: var(--stripes);
    -webkit-mask-image: var(--stripes);
  }
  .halo { background: radial-gradient(circle at 79% 34%,#ffec8e 0%,transparent 28%); opacity: .58; }

  [data-scene=blueprint] {
    background: linear-gradient(135deg,#c7e6fc,#a3cff5);
    color: #2676b9;
    --step: clamp(5px,2cqw,26px);
  }
  :global(.dark) [data-scene=blueprint] {
    background: linear-gradient(135deg,#061a39,#0c3d67);
    color: #4abfff;
  }
  .grid-lines {
    --major: calc(var(--step) * 5);
    --fine: color-mix(in srgb,currentColor 32%, transparent);
    background-image: linear-gradient(90deg,currentColor 1px,transparent 1px),
      linear-gradient(currentColor 1px,transparent 1px),
      linear-gradient(90deg,var(--fine) 1px,transparent 1px),
      linear-gradient(var(--fine) 1px,transparent 1px);
    background-size: var(--major) var(--major), var(--major) var(--major),
      var(--step) var(--step), var(--step) var(--step);
    opacity: .27;
  }
  .orbit {
    inset: 36% auto auto 79%;
    width: 26cqw;
    aspect-ratio: 1;
    transform: translate(-50%,-50%);
    border-radius: 50%;
    border: 1px dashed currentColor;
    outline: 1px solid currentColor;
    outline-offset: 2cqw;
    opacity: .43;
  }
  .orbit::before, .orbit::after { content: ""; position: absolute; background: currentColor; }
  .orbit::before { left: -30%; width: 160%; top: 50%; height: 1px; }
  .orbit::after { top: -30%; height: 160%; left: 50%; width: 1px; }
  .scan {
    width: 20%;
    background: linear-gradient(90deg,transparent,currentColor);
    border-right: 1px solid currentColor;
    opacity: 0;
  }

  /* 用户图片仍由外壳按原强度和铺放方式绘制。 */
  :global(:root[data-bg-image=true]) .scene.live { display: none; }

  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-ambient-effects=true]:not([data-reduced-motion=true])) .animate .motion {
      animation: var(--motion) ease-in-out infinite alternate;
    }
    .glow { --motion: workspace-breathe 9s; }
    .ribbon { --motion: workspace-drift 16s; }
    .mist { --motion: workspace-float 21s; }
    .halo { --motion: workspace-breathe 8s; }
    .scan { --motion: workspace-sweep 14s; }
  }
  @keyframes -global-workspace-breathe { from { opacity: .18; } to { opacity: .92; } }
  @keyframes -global-workspace-drift { from { transform: translate(-5%, -5%) rotate(-13deg); } to { transform: translate(4%, 5%) rotate(-6deg); } }
  @keyframes -global-workspace-float { from { transform: translateX(-14%); } to { transform: translateX(14%); } }
  @keyframes -global-workspace-sweep {
    0% { transform: translateX(-100%); opacity: 0; }
    30%, 75% { opacity: .16; }
    100% { transform: translateX(500%); opacity: 0; }
  }
</style>
