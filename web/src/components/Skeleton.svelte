<script>
  // The outline of what is about to appear. It waits a moment before it shows,
  // so a quick answer doesn't flash. kind: cards (inside a .grid), rows, doc,
  // stats, form, lines
  let { kind = 'rows', n = 6, label = 'Loading …' } = $props();
</script>

<div class="sk {kind}" role="status">
  <span class="sr-only">{label}</span>
  {#if kind === 'cards'}
    {#each Array(n) as _}
      <div class="card c" aria-hidden="true"><span class="bone sheet"></span><span class="bone line"></span><span class="bone line short"></span></div>
    {/each}
  {:else if kind === 'doc'}
    <div class="card" aria-hidden="true"><span class="bone sheet"></span></div>
    <div class="card pad" aria-hidden="true">{#each Array(7) as _, i}<span class="bone line" style:width="{[45, 90, 70, 82, 38, 76, 60][i]}%"></span>{/each}</div>
  {:else if kind === 'stats'}
    <div class="tiles" aria-hidden="true">{#each Array(8) as _}<div class="card pad"><span class="bone big"></span><span class="bone line short"></span></div>{/each}</div>
    <div class="card pad" aria-hidden="true"><span class="bone line short"></span><span class="bone chart"></span></div>
  {:else if kind === 'form'}
    <div class="card pad" aria-hidden="true"><span class="bone line short"></span>{#each Array(4) as _}<span class="bone field"></span>{/each}</div>
  {:else if kind === 'lines'}
    {#each Array(n) as _, i}<span class="bone line" aria-hidden="true" style:width="{[70, 52, 84, 60, 76, 45][i % 6]}%"></span>{/each}
  {:else}
    {#each Array(n) as _, i}
      <div class="r" aria-hidden="true"><span class="bone thumb"></span><span class="two"><span class="bone line" style:width="{[46, 62, 38, 54, 70, 42][i % 6]}%"></span><span class="bone line short"></span></span></div>
    {/each}
  {/if}
</div>

<style>
  .sk { display: flex; flex-direction: column; gap: 12px; animation: show 0.25s ease-out 0.12s backwards; }
  .cards { display: contents; }
  .cards .c { display: flex; flex-direction: column; gap: 8px; padding: 8px; animation: show 0.25s ease-out 0.12s backwards; }
  .bone { display: block; border-radius: 6px; background: linear-gradient(100deg, var(--thumb) 35%, color-mix(in srgb, var(--thumb) 50%, var(--card)) 50%, var(--thumb) 65%) 0 0 / 250% 100%; animation: sweep 1.5s linear infinite; }
  .sheet { aspect-ratio: 210 / 297; border-radius: 8px; }
  .line { height: 12px; }
  .short { width: 40%; }
  .big { height: 26px; width: 55%; }
  .field { height: 44px; border-radius: 10px; }
  .chart { height: 160px; }
  .pad { padding: 18px; display: flex; flex-direction: column; gap: 14px; }
  .r { display: flex; align-items: center; gap: 12px; padding: 10px 4px; }
  .r .thumb { width: 42px; aspect-ratio: 210 / 297; flex: none; }
  .r .two { flex: 1; display: flex; flex-direction: column; gap: 8px; }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 210px), 1fr)); gap: 12px; }
  @media (min-width: 900px) { .doc { display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(300px, 1fr); align-items: start; gap: 16px; } }
  @keyframes show { from { opacity: 0; } }
  @keyframes sweep { from { background-position: 100% 0; } to { background-position: -25% 0; } }
  @media (prefers-reduced-motion: reduce) { .bone, .sk, .cards .c { animation: none; } }
</style>
