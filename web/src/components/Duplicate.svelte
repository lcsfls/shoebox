<script>
  // "Looks like a document you already have": both next to each other, and
  // either one can go. The other document comes with /api/docs/{id}.
  import { api } from '../lib/api.js';
  import { toast } from '../lib/stores.js';
  import { formatDate, formatAmount } from '../lib/format.js';
  import { fade, scale } from 'svelte/transition';
  import { motion } from '../lib/motion.js';
  import Icon from './Icon.svelte';
  import Pages from './Pages.svelte';

  // onremove: deletes the document on the page (asks first); onclear: the hint is settled
  let { doc, other, editable = true, onremove, onclear } = $props();
  let open = $state(false);
  let busy = $state(false);
  let closer = $state();
  $effect(() => {
    if (!open) return;
    const back = document.activeElement;
    closer?.focus();
    const key = (e) => { if (e.key === 'Escape') open = false; };
    addEventListener('keydown', key);
    return () => { removeEventListener('keydown', key); back?.focus?.(); };
  });
  const where = (d) => (d.status === 'inbox' ? 'waiting in Review' : 'in the archive');
  const facts = (d) => [d.sender, d.date && formatDate(d.date), d.amount_cents != null && formatAmount(d.amount_cents)].filter(Boolean).join(' · ');

  async function keepBoth() {
    busy = true;
    try { await api.post(`/api/docs/${doc.id}/not-duplicate`); open = false; onclear?.(); } catch (e) { toast(e.message, 'error'); }
    busy = false;
  }
  async function removeOther() {
    if (!confirm(`Delete “${other.title || 'Untitled'}” (${where(other)})? The PDF goes to the trash folder on the server.`)) return;
    busy = true;
    try {
      await api.del(`/api/docs/${other.id}`);
      dispatchEvent(new CustomEvent('sb-doc-moved', { detail: other.id })); // gone from the list and the counts
      toast('Deleted the other one');
      open = false;
      onclear?.();
    } catch (e) { toast(e.message, 'error'); }
    busy = false;
  }
</script>

<div class="dup" role="note">
  <p class="head"><Icon name="copy" size={18} /><strong>Possible duplicate</strong></p>
  <p class="small">Looks like “<a href={other.status === 'inbox' ? `/review/${other.id}` : `/doc/${other.id}`}>{other.title || 'Untitled'}</a>”{facts(other) ? `, ${facts(other)}` : ''}, {where(other)}.</p>
  <div class="row">
    <button type="button" class="btn small" onclick={() => (open = true)}><Icon name="columns" size={16} />Compare</button>
    {#if editable}<button type="button" class="btn small ghost" onclick={keepBoth} disabled={busy}>Not a duplicate</button>{/if}
  </div>
</div>

{#if open}
  <button type="button" class="scrim" onclick={() => (open = false)} aria-label="Close" tabindex="-1" transition:fade={motion({ duration: 150 })}></button>
  <div class="dlg card" role="dialog" aria-modal="true" aria-label="Compare the two documents" transition:scale={motion({ start: 0.97, duration: 180 })}>
    <header>
      <h2>The same document?</h2>
      {#if editable}<button type="button" class="btn small" onclick={keepBoth} disabled={busy}>Keep both</button>{/if}
      <button type="button" class="btn ghost iconbtn" bind:this={closer} onclick={() => (open = false)} aria-label="Close"><Icon name="close" /></button>
    </header>
    <div class="both">
      {#each [[doc, 'This one'], [other, 'The other one']] as [d, name] (d.id)}
        <section aria-label={name}>
          <div class="what">
            <div class="grow"><strong>{name}</strong><span class="muted small">{d.title || 'Untitled'}{facts(d) ? ` · ${facts(d)}` : ''}</span>
              <span class="muted small">added {formatDate(d.created_at.slice(0, 10))}, {where(d)} · {d.pages} page{d.pages === 1 ? '' : 's'}</span></div>
            {#if editable}<button type="button" class="btn small danger" onclick={() => { if (d === doc) { open = false; onremove?.(); } else removeOther(); }} disabled={busy}><Icon name="trash" size={16} />Delete</button>{/if}
          </div>
          <div class="paper"><Pages doc={d} /></div>
        </section>
      {/each}
    </div>
  </div>
{/if}

<style>
  .dup { padding: 12px 14px; border-radius: 10px; background: var(--warn); color: var(--warn-ink); display: flex; flex-direction: column; gap: 6px; }
  .dup a { color: inherit; font-weight: 600; }
  .head { display: flex; align-items: center; gap: 8px; }
  .row { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 2px; }
  .row .ghost { color: inherit; }
  .scrim { position: fixed; inset: 0; background: rgb(26 23 20 / 0.55); z-index: 60; border: 0; }
  .dlg { position: fixed; z-index: 61; inset: 3vh max(12px, calc(50vw - 850px)); display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 20px 60px rgb(0 0 0 / 0.3); color: var(--ink); }
  header { display: flex; align-items: center; gap: 12px; padding: 12px 12px 10px 18px; border-bottom: 1px solid var(--line); }
  header h2 { flex: 1; }
  .both { flex: 1; min-height: 0; display: grid; grid-template-columns: 1fr 1fr; grid-template-rows: minmax(0, 1fr); }
  section { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  section + section { border-left: 1px solid var(--line); }
  .what { display: flex; align-items: flex-start; gap: 10px; padding: 12px 14px; }
  .what .grow { flex: 1; min-width: 0; display: flex; flex-direction: column; overflow-wrap: anywhere; }
  .danger { color: var(--danger); }
  .paper { flex: 1; min-height: 0; overflow: auto; padding: 0 14px 14px; overscroll-behavior: contain; }
  @media (max-width: 760px) {
    .dlg { inset: 0; border-radius: 0; }
    .what { flex-direction: column; padding: 10px; }
    .paper { padding: 0 8px 8px; }
  }
</style>
