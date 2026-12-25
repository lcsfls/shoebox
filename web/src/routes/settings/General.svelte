<script>
  import { season, setMode } from '../../lib/season.js';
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

  const editions = [
    { key: 'halloween', name: 'Halloween', when: '15 October to 1 November', effect: 'spooks', effectName: 'Bats, cobwebs and a spider',
      about: 'Pumpkin colours, cobwebs that grow in the corners of the cards until the pointer sweeps them away, a shy spider and a few bats.' },
    { key: 'mode', name: 'Winter', when: '1 December to 6 January', effect: 'snow', effectName: 'Snow',
      about: 'Snow that settles on the cards while the page stays open. Push the pointer along a snowy edge from left to right and it rolls into a snowball.' },
  ];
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
  {#each editions as e (e.key)}
    <h3>{e.name}</h3>
    <p class="muted">{e.about}</p>
    <div class="choices" role="radiogroup" aria-label="{e.name} edition">
      {#each [['auto', 'Automatic', e.when], ['on', 'Always on', ''], ['off', 'Off', '']] as [v, label, hint]}
        <label class="check"><input type="radio" name="season-{e.key}" value={v} checked={$season[e.key] === v} onchange={() => season.update((s) => setMode(s, e.key, v))} /><span>{label}{#if hint}<span class="muted small">{' · '}{hint}</span>{/if}</span></label>
      {/each}
    </div>
    <label class="check"><input type="checkbox" bind:checked={$season[e.effect]} disabled={$season[e.key] === 'off'} /> {e.effectName}</label>
  {/each}
  <h3>Companion</h3>
  <label class="check"><input type="checkbox" bind:checked={$season.companion} disabled={$season.mode === 'off' && $season.halloween === 'off'} /> A small shoebox in the corner, with a hat for the season</label>
  <p class="hint">Stored in this browser only. Only one edition can be always on. With reduced motion set on the device there is no snow, and no bats, webs or spider.</p>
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
  .seasons h3 { margin: 1.2rem 0 0.3rem; font-size: 1rem; }
  .seasons .choices { display: flex; flex-direction: column; gap: 8px; margin: 0.6rem 0 0.9rem; }
  .seasons > .check { margin-top: 8px; }
  .two { display: grid; gap: 12px; }
  @media (min-width: 640px) { .two { grid-template-columns: 1fr 1fr; } }
  .statslink { flex-direction: row !important; align-items: center; text-decoration: none; color: var(--ink); }
  @media (min-width: 900px) { .statslink { display: none !important; } }
</style>
