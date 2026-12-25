<script>
  import { fileVersion } from '../lib/format.js';
  // The pages of a document as images (phones can't show PDFs inline).
  let { doc } = $props();
  let pages = $derived(Array.from({ length: Math.max(doc.pages || 1, 1) }, (_, i) => i + 1));
</script>

<div class="wrap"><div class="pages" class:many={pages.length > 1}>
  {#each pages as n (n)}
    <a class="pg card" href="/api/docs/{doc.id}/pdf" target="_blank" rel="noopener" aria-label="Page {n}, open the PDF">
      <img src="/api/docs/{doc.id}/page/{n}?v={fileVersion(doc)}" alt="Page {n}" loading={n > 2 ? 'lazy' : 'eager'} decoding="async" />
    </a>
  {/each}
</div></div>

<style>
  .wrap { container-type: inline-size; }
  .pages { display: flex; flex-direction: column; gap: 12px; }
  /* a large screen: two pages next to each other, a single one not larger than it helps */
  @container (min-width: 1000px) { .pages.many { display: grid; grid-template-columns: 1fr 1fr; align-items: start; } .pages:not(.many) { max-width: 1000px; } }
  .pg { display: block; overflow: hidden; background: var(--thumb); min-height: 200px; }
  .pg img { width: 100%; height: auto; background: #fff; }
</style>
