<script>
  import Skeleton from '../components/Skeleton.svelte';
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { uploadFiles, uploading } from '../lib/uploads.js';
  import { dragging } from '../lib/drop.js';
  import { toast, counts, canAdd, intakeLibrary, libraries, askOn, user } from '../lib/stores.js';
  import { edition, greeting, now } from '../lib/season.js';
  import LibrarySwitch from '../components/LibrarySwitch.svelte';
  import { fly } from 'svelte/transition';
  import { motion } from '../lib/motion.js';
  import { tagInfo, colorFor } from '../lib/tags.js';
  import { navigate } from '../lib/router.js';
  import { formatDate, fileVersion } from '../lib/format.js';
  import Icon from '../components/Icon.svelte';
  import Thumb from '../components/Thumb.svelte';
  import Jobs from '../components/Jobs.svelte';
  import { dueLabel, overdue } from '../lib/docform.js';

  let data = $state(null);
  let q = $state('');
  let fileInput = $state();

  let todo = $state([]); // deadlines and things to do, from every library one can read
  let split = $derived(todo.length > 0 || data?.review.length > 0);
  async function load() {
    api.get('/api/todo').then((r) => (todo = r.docs)).catch(() => {});
    try {
      data = await api.get('/api/overview');
      counts.set({ inbox: data.inbox, busy: data.busy, filed: data.filed, missing: data.missing });
    } catch (e) {
      toast(e.message, 'error');
    }
  }
  onMount(load);

  function search(e) {
    e.preventDefault();
    // a question goes to "Ask" (when an AI model is set up)
    if ($askOn && /\?\s*$/.test(q)) { navigate('/ask?q=' + encodeURIComponent(q.trim())); return; }
    navigate('/archive' + (q.trim() ? '?q=' + encodeURIComponent(q.trim()) : ''));
  }

  async function done(d) {
    try {
      await api.patch(`/api/docs/${d.id}`, { done: true });
      todo = todo.filter((x) => x.id !== d.id);
      toast(`Done: ${d.title || 'document'}`);
    } catch (err) { toast(err.message, 'error'); }
  }
  const libName = (id) => ($libraries.length > 1 ? $libraries.find((l) => l.id === id)?.name || '' : '');

  async function onFiles(e) {
    const files = [...e.target.files];
    e.target.value = '';
    await uploadFiles(files);
  }
</script>

<div class="page home" class:wide={split}>
  {#if $edition}
    <h1 class="greeting">
      {#if $edition === 'halloween'}
        <svg class="pumpkin" viewBox="0 0 40 36" aria-hidden="true">
          <path d="M19 8 q-1 -5 4 -7 l2 2 q-3 2 -2 5z" fill="#5d7a3a" />
          <ellipse cx="11" cy="21" rx="10" ry="13" fill="#d9660f" /><ellipse cx="29" cy="21" rx="10" ry="13" fill="#d9660f" />
          <ellipse cx="20" cy="21" rx="10" ry="14" fill="#ee7d1c" />
          <g class="glow"><path d="M9 19 l4 -6 l4 6z M23 19 l4 -6 l4 6z M8 24 l4 2 l3 -2 l5 3 l5 -3 l3 2 l4 -2 q-3 8 -12 8 t-12 -8z" /></g>
        </svg>
      {:else if $edition === 'easter'}
        <svg class="mark" viewBox="0 0 28 36" aria-hidden="true">
          <path d="M14 35 C2 35 1 19 7 9 C10 3 18 3 21 9 C27 19 26 35 14 35z" fill="#e86a8a" />
          <path d="M4.5 17 l3 -3 3.2 3 3.3 -3 3.3 3 3.2 -3 3 3" stroke="#fff3cf" stroke-width="2.2" fill="none" /><path d="M3.5 25 h21" stroke="#8fd0e6" stroke-width="3" />
        </svg>
      {:else if $edition === 'summer'}
        <svg class="mark sun" viewBox="0 0 40 40" aria-hidden="true">
          <g stroke="#f2a91c" stroke-width="3" stroke-linecap="round">{#each Array(8) as _, i}<path d="M20 6 V2.5" transform="rotate({i * 45} 20 20)" />{/each}</g>
          <circle cx="20" cy="20" r="9.5" fill="#f9c531" />
        </svg>
      {:else}<span class="star" aria-hidden="true">✻</span>{/if}
      {greeting($edition, $now)}, {$user?.name?.split(' ')[0]}
    </h1>
  {/if}
  <form class="search snowcap" role="search" onsubmit={search}>
    <Icon name="search" />
    <label class="sr-only" for="home-q">Search documents</label>
    <input id="home-q" type="search" bind:value={q} placeholder={$askOn ? 'Search, or ask a question?' : 'Search text, sender, tags …'} enterkeyhint="search" />
  </form>

  <div class="mobile-only libtop"><LibrarySwitch compact /></div>
  {#if $canAdd}
  <div class="actions">
    <a class="scan snowcap" href="/scan">
      <span class="scan-icon"><Icon name="scan" size={30} /></span>
      <span class="scan-text"><strong>Scan a document</strong><span>Several pages, straightened automatically{#if $libraries.length > 1}{' · '}into {$intakeLibrary?.name}{/if}</span></span>
    </a>
    <button class="btn up" class:hover={$dragging} onclick={() => fileInput.click()} disabled={$uploading > 0}>
      <Icon name="upload" />
      <span>{$uploading ? `Uploading ${Math.round($uploading * 100)} %` : 'Upload a PDF or photo'}</span>
      <span class="drop-hint muted small">or drop files here</span>
    </button>
    <input bind:this={fileInput} type="file" accept="application/pdf,image/*" multiple hidden onchange={onFiles} />
  </div>
  {/if}

  <Jobs onChange={load} />

  <div class="cols" class:split>
  {#if split}
  <div class="left">
  {#if todo.length}
    <section aria-label="To do">
      <div class="sec-head"><h2>To do</h2><span class="muted small">{todo.length}</span></div>
      <ul class="todo">
        {#each todo as d (d.id)}
          <li class:late={overdue(d.due)} transition:fly={motion({ y: -6, duration: 160 })}>
            <a href="/doc/{d.id}" class="what">
              <strong>{d.action || d.title || 'Untitled'}</strong>
              <span class="muted small">{d.action ? d.title : ''}{d.sender ? ` · ${d.sender}` : ''}{libName(d.library_id) ? ` · ${libName(d.library_id)}` : ''}</span>
            </a>
            {#if d.due}<span class="due">{dueLabel(d.due)}</span>{/if}
            <button class="btn small" onclick={() => done(d)} aria-label="Mark “{d.action || d.title}” done"><Icon name="check" />Done</button>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
    {#if data?.review.length}
      <section>
        <div class="sec-head">
          <h2>To review</h2>
          <a href="/review">{data.inbox} waiting</a>
        </div>
        <div class="strip">
          {#each data.review as d (d.id)}
            <a class="mini card" href="/review/{d.id}">
              <Thumb id={d.id} updated={fileVersion(d)} />
              <span class="mini-title">{d.title || d.sender || 'New document'}</span>
              <span class="muted small">{d.date ? formatDate(d.date) : 'no date'}</span>
            </a>
          {/each}
        </div>
      </section>
    {/if}
  </div>
  {/if}
  {#if data}
    <section class="right">
      <div class="sec-head">
        <h2>Recently filed</h2>
        {#if data.filed}<a href="/archive">All {data.filed}</a>{/if}
      </div>
      {#if data.recent.length}
        <ul class="recent">
          {#each data.recent as d, i (d.id)}
            <li in:fly={motion({ y: 6, duration: 220, delay: Math.min(i, 8) * 30 })}>
              <a href="/doc/{d.id}">
                <span class="r-thumb"><Thumb id={d.id} updated={fileVersion(d)} /></span>
                <span class="grow">
                  <span class="r-title">{d.title || 'Untitled'}{#if d.sender}{' '}<span class="muted">· {d.sender}</span>{/if}</span>
                  <span class="mono muted path">{d.path}</span>
                  {#if d.tags?.length}<span class="r-tags">{#each d.tags.slice(0, 3) as t (t)}<span class="chip" data-c={colorFor(t, $tagInfo)}>{t}</span>{/each}</span>{/if}
                </span>
                {#if d.date}<span class="r-date muted small">{formatDate(d.date)}</span>{/if}
              </a>
            </li>
          {/each}
        </ul>
      {:else}
        <div class="empty card">
          <p><strong>Nothing filed yet.</strong></p>
          <p class="muted">Scan your first letter, upload PDFs, copy files into the archive folder, or bring everything over from Paperless under <a href="/settings/import">Settings → Import</a>.</p>
        </div>
      {/if}
    </section>
  {:else}
    <Skeleton n={6} />
  {/if}
  </div>
</div>

<style>
  .greeting { display: flex; align-items: center; justify-content: center; gap: 0.5em; margin: 0.6rem 0 1.4rem; font-family: var(--serif, Georgia, serif); font-weight: 500; font-size: clamp(1.6rem, 4vw, 2.3rem); letter-spacing: -0.01em; }
  .greeting .star { color: var(--accent); font-size: 0.8em; animation: twinkle 3.2s ease-in-out infinite; }
  .greeting .pumpkin { width: 1.15em; flex: none; }
  .greeting .mark { height: 1.1em; flex: none; }
  .greeting .sun { animation: turn 40s linear infinite; }
  @keyframes turn { to { transform: rotate(360deg); } }
  .greeting .glow { fill: #ffd65c; animation: candle 2.7s linear infinite; }
  @keyframes candle { 0%, 100% { fill: #ffd65c; } 18% { fill: #ffc02e; } 27% { fill: #ffe38a; } 52% { fill: #ffb21f; } 61% { fill: #ffdc70; } 83% { fill: #ffc640; } }
  @keyframes twinkle { 0%, 100% { opacity: 0.55; transform: rotate(0); } 50% { opacity: 1; transform: rotate(30deg); } }
  @media (prefers-reduced-motion: reduce) { .greeting .star, .greeting .glow, .greeting .sun { animation: none; } }
  .libtop { margin-bottom: 12px; }
  .todo { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .todo li { display: flex; align-items: center; gap: 12px; padding: 10px 12px; background: var(--card); border: 1px solid var(--line); border-radius: 12px; }
  .todo li.late { border-color: #B3261E; }
  .todo .what { flex: 1; min-width: 0; display: flex; flex-direction: column; text-decoration: none; color: var(--ink); }
  .todo .what > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .todo .due { font-size: 0.85rem; font-weight: 600; color: var(--warn-ink); background: var(--warn); padding: 3px 9px; border-radius: 999px; white-space: nowrap; }
  .todo li.late .due { background: #B3261E; color: #fff; }
  .home { display: flex; flex-direction: column; gap: 20px; max-width: 1100px; }
  .search { display: flex; align-items: center; gap: 10px; padding: 0 14px; background: var(--card); border: 1px solid var(--line); border-radius: 14px; color: var(--muted); }
  .search input { border: 0; background: transparent; min-height: 52px; padding: 0; }
  .search:focus-within { outline: 2px solid var(--accent); outline-offset: 2px; }
  .search input:focus-visible { outline: none; }
  .actions { display: grid; gap: 10px; }
  .scan { display: flex; align-items: center; gap: 16px; min-height: 108px; padding: 0 22px; border-radius: 20px; background: var(--accent); color: var(--on-accent); text-decoration: none; transition: transform 0.15s, background 0.15s; }
  .scan:hover { background: var(--accent-hover); }
  .scan:active { transform: scale(0.99); }
  .scan-icon { width: 58px; height: 58px; border-radius: 16px; background: color-mix(in srgb, var(--on-accent) 16%, transparent); display: grid; place-items: center; flex: none; }
  .scan-text { display: flex; flex-direction: column; gap: 2px; }
  .scan-text strong { font-size: 1.25rem; font-weight: 650; }
  .scan-text span { opacity: 0.85; font-size: 0.92rem; }
  .up { min-height: 52px; border-radius: 14px; }
  .up.hover { border: 2px dashed var(--accent); background: var(--chip); }
  .drop-hint { display: none; font-weight: 400; }
  @media (pointer: fine) { .drop-hint { display: block; } }
  @media (min-width: 700px) {
    .actions { grid-template-columns: 2fr 1fr; }
    .up { min-height: 108px; border-radius: 20px; flex-direction: column; }
  }
  section { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
  .sec-head { display: flex; align-items: baseline; justify-content: space-between; }
  .sec-head a { font-weight: 500; text-decoration: none; }
  .strip { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(130px, 150px); gap: 10px; overflow-x: auto; padding-bottom: 6px; scroll-snap-type: x proximity; }
  .mini { display: flex; flex-direction: column; gap: 6px; padding: 8px; text-decoration: none; color: var(--ink); scroll-snap-align: start; }
  .mini-title { font-weight: 600; font-size: 0.88rem; line-height: 1.3; overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; }
  .recent { list-style: none; margin: 0; padding: 0; }
  .r-thumb { width: 42px; flex: none; }
  .r-thumb :global(.thumb) { border-radius: 5px; box-shadow: 0 0 0 1px var(--line); }
  .r-tags { display: flex; gap: 4px; margin-top: 4px; overflow: hidden; }
  .r-tags .chip { min-height: 20px; font-size: 0.72rem; padding: 0 7px; }
  .r-date { flex: none; font-variant-numeric: tabular-nums; }
  .recent a { display: flex; align-items: center; gap: 12px; padding: 10px 4px; border-bottom: 1px solid var(--line); color: var(--ink); text-decoration: none; }
  .recent a:hover .r-title { color: var(--accent); }
  .recent .grow { display: flex; flex-direction: column; min-width: 0; }
  .r-title { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .path { font-size: 0.78rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .empty { padding: 18px; display: flex; flex-direction: column; gap: 6px; }
  .cols, .left { display: flex; flex-direction: column; gap: 20px; min-width: 0; }
  /* a large screen: what waits for you on the left, what was filed on the right */
  @media (min-width: 1700px) {
    .home { max-width: 1400px; }
    .home.wide { max-width: 2000px; }
    .cols.split { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); column-gap: 36px; align-items: start; }
  }
</style>
