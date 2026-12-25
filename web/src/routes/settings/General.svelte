<script>
  import Skeleton from '../../components/Skeleton.svelte';
  import { season, setMode, editions } from '../../lib/season.js';
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { toast, user, can } from '../../lib/stores.js';
  import { previewPath } from '../../lib/format.js';
  import { loadSettings, saveSettings } from './useSettings.js';
  import Icon from '../../components/Icon.svelte';

  let { version = '', cycleTheme, theme } = $props();
  let s = $state(null);
  let busy = $state(false);
  const sample = { title: 'Stromrechnung Oktober', sender: 'Stadtwerke', date: '2026-10-24', tags: ['Strom'], id: 42 };

  onMount(async () => { if (can($user, 'admin')) s = (await loadSettings()).settings; });

  async function save(e) {
    e.preventDefault();
    busy = true;
    try { await saveSettings(s); toast('Saved'); } catch (err) { toast(err.message, 'error'); } finally { busy = false; }
  }
  async function logout() {
    await api.post('/api/logout').catch(() => {});
    user.set(null);
  }
</script>

{#if s}
  <form class="card sec" onsubmit={save}>
    <h2>Filing</h2>
    <label class="field">File name pattern
      <input type="text" bind:value={s.pattern} class="mono" />
      <span class="hint">Placeholders: {'{year} {month} {day} {date} {sender} {title} {tags} {id}'}. Slashes make folders.</span>
    </label>
    <p class="small">Example: <span class="mono">{previewPath(s.pattern, sample)}</span></p>
    <label class="check"><input type="checkbox" bind:checked={s.sidecar} />
      <span>A .md file next to every filed PDF<span class="hint">Same name, with title, sender, date, tags, keywords, the summary, the deadline and the notes, readable without Shoebox (any file manager, Obsidian …). It moves along when the PDF is renamed or moved. Written when a document is filed or saved.</span></span></label>
    <label class="check"><input type="checkbox" bind:checked={s.learn} />
      <span>Suggest tags and senders from similar documents<span class="hint">A new letter gets the tags that most of the closest filed documents share. They show with a dashed outline in Review.</span></span></label>
    <label class="field">Stamps
      <select bind:value={s.stamp_lang}><option value="de">German first (Eingang, Bezahlt)</option><option value="en">English first (Received, Paid)</option></select>
      <span class="hint">Each stamp can still be switched to the other language when placing it.</span>
    </label>
    <div class="two">
      <label class="field">“Received” in German<input type="text" bind:value={s.stamp_in} maxlength="24" placeholder="Eingang" /></label>
      <label class="field">“Paid” in German<input type="text" bind:value={s.stamp_paid} maxlength="24" placeholder="Bezahlt" /></label>
      <label class="field">“Received” in English<input type="text" bind:value={s.stamp_in_en} maxlength="24" placeholder="Received" /></label>
      <label class="field">“Paid” in English<input type="text" bind:value={s.stamp_paid_en} maxlength="24" placeholder="Paid" /></label>
    </div>
    <label class="field">Documents read at the same time
      <select bind:value={s.workers}><option value={1}>1 (small servers)</option><option value={2}>2</option><option value={3}>3</option><option value={4}>4</option></select>
      <span class="hint">Takes effect after a restart.</span>
    </label>
    <div class="actions"><button class="btn primary" disabled={busy}>Save</button></div>
  </form>
{:else if can($user, 'admin')}
  <Skeleton kind="form" />
{/if}

<a class="card sec statslink" href="/stats"><Icon name="chart" /><span class="grow"><strong>Statistics</strong><span class="muted small"> · pages scanned, documents, senders and more</span></span></a>

<div class="card sec">
  <h2>Appearance</h2>
  <div class="actions">
    <button class="btn" onclick={cycleTheme}><Icon name={theme === 'dark' ? 'moon' : theme === 'light' ? 'sun' : 'auto'} />
      {theme === 'system' ? 'Follows the system' : theme === 'dark' ? 'Dark' : 'Light'}</button>
    <span class="hint">Tap to switch. Stored in this browser only.</span>
  </div>
</div>

<div class="card sec seasons">
  <h2>Seasonal editions</h2>
  <p class="muted">For a few days a year Shoebox dresses up. Set one to <em>Always on</em> to see it now.</p>
  {#each editions as e (e.id)}
    <div class="edition">
      <div class="grow">
        <h3>{e.name}<span class="muted small">{' · '}{e.when}</span></h3>
        <p class="muted small">{e.about}</p>
        <label class="check small"><input type="checkbox" bind:checked={$season[e.effect]} disabled={$season[e.key] === 'off'} /> {e.effectName}</label>
      </div>
      <select aria-label="{e.name} edition" value={$season[e.key]} onchange={(ev) => season.update((s) => setMode(s, e.key, ev.currentTarget.value))}>
        <option value="auto">Automatic</option><option value="on">Always on</option><option value="off">Off</option>
      </select>
    </div>
  {/each}
  <label class="check"><input type="checkbox" bind:checked={$season.companion} disabled={editions.every((e) => $season[e.key] === 'off')} /> The companion: a small shoebox in the corner, with a hat for the season</label>
  <p class="hint">Stored in this browser only. Only one edition can be always on. With reduced motion set on the device nothing falls, flies or grows.</p>
</div>

<div class="card sec">
  <h2>Account</h2>
  <p>Signed in as <strong>{$user?.name}</strong> ({$user?.username}, {$user?.role}). Shoebox {version}.</p>
  <div class="actions">
    <a class="btn" href="/settings/account"><Icon name="key" />Passkeys and password</a>
    <button class="btn" onclick={logout}><Icon name="logout" />Sign out</button>
  </div>
</div>

<style>
  .edition { display: flex; align-items: flex-start; gap: 16px; padding: 14px 0; border-top: 1px solid var(--line); }
  .edition h3 { margin: 0; font-size: 1rem; }
  .edition h3 span { font-weight: 400; }
  .edition p { margin: 4px 0 8px; }
  .edition select { width: auto; flex: none; }
  .seasons > .check { padding-top: 14px; border-top: 1px solid var(--line); }
  @media (max-width: 560px) { .edition { flex-direction: column; gap: 10px; } .edition select { width: 100%; } }
  .two { display: grid; gap: 12px; }
  @media (min-width: 640px) { .two { grid-template-columns: 1fr 1fr; } }
  .statslink { flex-direction: row !important; align-items: center; text-decoration: none; color: var(--ink); }
  @media (min-width: 900px) { .statslink { display: none !important; } }
</style>
