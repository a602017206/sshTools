<script>
  export let name;
  export let size = 16;
  const paths = {
    memory:'M6 6h12v12H6zM10 10h4v4h-4zM9 3v3m6-3v3m-6 12v3m6-3v3M3 9h3m-3 6h3m12-6h3m-3 6h3',
    keys:'M4 6a8 3 0 1 0 16 0 8 3 0 1 0-16 0M4 6v12c0 4 16 4 16 0V6M4 12c0 4 16 4 16 0',
    target:'M3 12a9 9 0 1 0 18 0 9 9 0 1 0-18 0M8 12a4 4 0 1 0 8 0 4 4 0 1 0-8 0M12 12l8-8',
    pulse:'M2 12h5l3-9 4 18 3-9h5',
    cluster: 'M4 13V4h6v9zm10-5V4h6v4zm0 12v-8h6v8zM4 20v-3h6v3z',
    groups: 'M15 20v-2a4 4 0 0 0-4-4H7a4 4 0 0 0-4 4v2M9 3a3.5 3.5 0 1 0 .001 7A3.5 3.5 0 0 0 9 3M16 4a3.5 3.5 0 0 1 0 6.5M21 20v-2a4 4 0 0 0-3-3.9',
    brokers:'M3 4h18v6H3zM3 14h18v6H3zM6 7h1m-1 10h1m5-10h6m-6 10h6',
    metadata:'m12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5',
    partitions:'M3 4h18v16H3zM9 4v16M15 4v16',
    consume:'M5 4h14l3 11v5H2v-5L5 4Zm-3 11h6l1 2h6l1-2h6M12 7v6m-3-3 3 3 3-3',
    send:'M21.5 2.5 15 21l-4.5-7.5L3 9zM10.5 13.5l11-11',
    sync:'M3 10a9 9 0 0 1 15-5l2 2M20 2v5h-5M21 14a9 9 0 0 1-15 5l-2-2m0 5v-5h5',
    chart:'M2 17l6-7 5 4 8-10m-6 0h6v6',
    topic:'M4 5h16M4 12h16M4 19h16M8 3v4m8 3v4m-6 3v4',
    search:'M10 3a7 7 0 1 1-.001 14A7 7 0 0 1 10 3m5 12 6 6',
    crown:'M3 6l5 5 4-7 4 7 5-5-2 11H5zM6 20h12',
    arrow:'M5 12h14m-6-6 6 6-6 6'
  };
</script>
<svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
  <path d={paths[name]} />
</svg>
