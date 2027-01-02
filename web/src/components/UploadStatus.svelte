<script>
  // At the bottom of the menu: what is being sent and read, and how it went.
  import { slide } from 'svelte/transition';
  import { sending, uploading } from '../lib/uploads.js';
  import { jobs, batch, isBusy, refresh, dismiss } from '../lib/jobs.js';
  import { motion } from '../lib/motion.js';
  import Icon from './Icon.svelte';
  import { onMount } from 'svelte';

  onMount(refresh);
  const files = (n, word) => `${n} ${word}${n === 1 ? '' : 's'}`;
  let sent = $derived($sending.reduce((n, u) => n + u.files, 0));
  let mine = $derived($batch ? $jobs.filter((j) => $batch.ids?.has(j.id)) : []);
  let busy = $derived($batch?.busy || 0);
  let now = $derived(mine.find((j) => j.state === 'working') || mine.find(isBusy));
  let failed = $derived(mine.filter((j) => j.state === 'failed'));
  let read = $derived(mine.filter((j) => j.state === 'done').length);

  // when all is read, the result stays for a little while
  let fresh = $state(false);
  let runs = $derived($batch?.runs || 0);
  $effect(() => {
    if (!runs) return;
    fresh = true;
    const timer = setTimeout(() => (fresh = false), 12000);
    return () => clearTimeout(timer);
  });
  let ready = $derived(fresh && !busy && read > 0);
</script>

{#if sent || busy || ready || failed.length}
  <div class="status small" role="group" aria-label="Uploads" transition:slide={motion({ duration: 200 })}>
    {#if sent}
      {@const p = Math.round($uploading * 100)}
      <div class="row"><Icon name="upload" size={16} /><span class="grow">{p >= 100 ? 'Saving' : 'Uploading'} {files(sent, 'file')}</span><span class="muted num">{p} %</span></div>
      <div class="bar" role="progressbar" aria-label="Uploading" aria-valuemin="0" aria-valuemax="100" aria-valuenow={p}><i style:width="{p}%"></i></div>
    {/if}
    {#if busy}
      {@const total = $batch.total}
      <div class="row"><span class="spinner" aria-hidden="true"></span><span class="grow">{total === 1 ? 'Reading' : `Reading ${Math.min(total, total - busy + 1)} of ${total}`}</span></div>
      {#if total > 1}<div class="bar" role="progressbar" aria-label="Reading" aria-valuemin="0" aria-valuemax={total} aria-valuenow={total - busy}><i style:width="{((total - busy) / total) * 100}%"></i></div>{/if}
      {#if now}<div class="name" title={now.name}>{now.name}</div><div class="muted">{now.state === 'queued' ? 'Waiting …' : now.step || 'Working …'}</div>{/if}
    {:else if ready}
      <a class="row done" href="/review"><Icon name="check" size={16} /><span>{files(read, 'document')} read</span></a>
    {/if}
    {#each failed.slice(0, 2) as j (j.id)}
      <div class="row bad"><Icon name={j.doc_id ? 'copy' : 'warn'} size={16} />
        <span class="grow"><span class="name" title={j.name}>{j.name}</span>{#if j.doc_id}<a href="/doc/{j.doc_id}" title={j.error}>Already there</a>{:else}<span class="err">{j.error}</span>{/if}</span>
        <button class="x" onclick={() => dismiss(j.id)} aria-label="Dismiss {j.name}"><Icon name="close" size={14} /></button></div>
    {/each}
    {#if failed.length > 2}<a href="/">{failed.length - 2} more on Home</a>{/if}
  </div>
{/if}

<style>
  .status { align-self: stretch; display: flex; flex-direction: column; gap: 6px; padding: 2px 0 6px; min-width: 0; }
  .row { display: flex; align-items: center; gap: 8px; min-width: 0; font-weight: 550; }
  .row :global(svg) { flex: none; }
  .grow { flex: 1; min-width: 0; }
  .num { font-variant-numeric: tabular-nums; font-weight: 400; }
  .name { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bar { height: 6px; border-radius: 3px; background: var(--thumb); overflow: hidden; }
  .bar i { display: block; height: 100%; border-radius: 3px; background: var(--accent); transition: width 0.3s ease-out; }
  .done { color: var(--ok); text-decoration: none; }
  .done:hover span { text-decoration: underline; }
  .bad { align-items: flex-start; font-weight: 400; }
  .bad > :global(svg) { margin-top: 2px; color: var(--warn-ink); }
  .err { display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; color: var(--muted); }
  .x { border: 0; background: none; color: var(--muted); padding: 3px; cursor: pointer; border-radius: 6px; line-height: 0; }
  .x:hover { color: var(--ink); }
  .spinner { width: 14px; height: 14px; margin: 1px; flex: none; border-radius: 50%; border: 2px solid var(--line-strong); border-top-color: var(--accent); animation: spin 0.8s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .spinner { animation-duration: 3s; } .bar i { transition: none; } }
</style>
