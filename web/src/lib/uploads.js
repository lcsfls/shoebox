// Uploading files (from the picker or dropped anywhere on the page).
import { upload } from './api.js';
import { toast, counts, intakeQuery, intakeLibrary, libraries } from './stores.js';
import { refresh } from './jobs.js';
import { get, writable, derived } from 'svelte/store';

/** The uploads on their way: { files, size, sent: 0..1 }; more can be dropped meanwhile. */
export const sending = writable([]);
/** How far they are together, 0..1; 0 = idle. */
export const uploading = derived(sending, (l) => {
  const size = l.reduce((n, u) => n + u.size, 0);
  return l.length ? Math.max(0.01, l.reduce((n, u) => n + u.sent * u.size, 0) / (size || 1)) : 0;
});

const accepted = (f) => f.type === 'application/pdf' || f.type.startsWith('image/') || /\.(pdf|jpe?g|png|tiff?|webp|heic)$/i.test(f.name);

export async function uploadFiles(list) {
  const files = [...list].filter(accepted);
  const skipped = list.length - files.length;
  if (skipped) toast(`${skipped} file${skipped === 1 ? ' is' : 's are'} not a PDF or photo and ${skipped === 1 ? 'was' : 'were'} left out.`, 'error', 5000);
  if (!files.length) return false;
  const fd = new FormData();
  files.forEach((f) => fd.append('files', f, f.name));
  const me = { files: files.length, size: files.reduce((n, f) => n + f.size, 0), sent: 0 };
  sending.update((l) => [...l, me]);
  try {
    await upload('/api/upload' + intakeQuery(), fd, (p) => { me.sent = p; sending.update((l) => [...l]); });
    const into = get(libraries).length > 1 ? ` into “${get(intakeLibrary)?.name}”` : '';
    toast(files.length === 1 ? `Uploaded${into}. Reading the text …` : `${files.length} files uploaded${into}. Reading the text …`);
    counts.update((c) => ({ ...c, busy: c.busy + files.length }));
    await refresh(); // so the status goes straight on from sending to reading
    return true;
  } catch (err) {
    toast(err.message, 'error', 6000);
    return false;
  } finally {
    sending.update((l) => l.filter((x) => x !== me));
  }
}
