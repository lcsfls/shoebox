// What the server is reading, in one place: for the lists on Home and in
// Review, and for the status at the bottom of the menu.
import { writable, get } from 'svelte/store';
import { api } from './api.js';
import { counts } from './stores.js';

export const jobs = writable([]);
export const isBusy = (j) => j.state === 'queued' || j.state === 'working';

/** A run of work: everything that came in since the last time all was done.
 *  The first look only learns what is over already. */
export function nextBatch(prev, list) {
  const busy = list.filter(isBusy);
  const newest = Math.max(0, ...list.map((j) => j.id));
  const fresh = prev && newest >= prev.last ? list.filter((j) => j.id > prev.last) : []; // smaller numbers: the server was restarted
  const ids = new Set([...(prev?.busy ? prev.ids : []), ...busy.map((j) => j.id), ...fresh.map((j) => j.id)]);
  const runs = prev?.runs || 0; // how many came to their end
  if (!ids.size && prev) return { ...prev, last: newest, busy: 0 };
  return { ids, last: newest, busy: busy.length, total: ids.size, runs: ids.size && !busy.length ? runs + 1 : runs };
}
export const batch = writable(null);

let timer, loading = null, watchers = 0;
export function refresh() {
  clearTimeout(timer);
  return (loading ??= api.get('/api/jobs').then((list) => {
    jobs.set(list);
    batch.update((b) => nextBatch(b, list));
  }).catch(() => {}).finally(() => {
    loading = null;
    const busy = get(jobs).some(isBusy);
    if (busy || watchers) timer = setTimeout(refresh, busy ? 1500 : 8000);
  }));
}
/** Keeps looking while a list of jobs is on the page. */
export function watch() {
  watchers++;
  refresh();
  return () => { watchers--; };
}
counts.subscribe((c) => { if (c.busy && !get(jobs).some(isBusy)) refresh(); });

export async function dismiss(id) {
  await api.del(`/api/jobs/${id}`).catch(() => {});
  jobs.update((l) => l.filter((j) => j.id !== id));
}
