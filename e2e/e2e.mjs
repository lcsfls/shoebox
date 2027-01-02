// End-to-end run of Shoebox in a real browser, with screenshots of every
// screen (phone and desktop). Runs in CI against a freshly started server:
//   SB_URL=http://127.0.0.1:8080 SB_SETUP_CODE=… SB_ARCHIVE=… node e2e.mjs
import { chromium } from 'playwright';
import fs from 'node:fs';
import path from 'node:path';
import { startPaperless } from './paperless-mock.mjs';
import http from 'node:http';

const B = process.env.SB_URL || 'http://127.0.0.1:8080';
const CODE = process.env.SB_SETUP_CODE;
const ARCHIVE = process.env.SB_ARCHIVE;
const LETTER_PNG = process.env.SB_LETTER_PNG;
const LETTER_PDF = process.env.SB_LETTER_PDF;
const OUT = path.resolve('out');
fs.mkdirSync(OUT, { recursive: true });

const problems = [];
const log = (...a) => console.log('·', ...a);
let lastPage = null; // for a screenshot when something fails
function watch(page, tag) {
  lastPage = page;
  page.on('pageerror', (e) => problems.push(`${tag}: page error: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error' && !/favicon|404 \(Not Found\)/.test(m.text())) problems.push(`${tag}: console: ${m.text()}`); });
}
async function shot(page, name, full = false) {
  await page.waitForTimeout(350);
  await page.screenshot({ path: path.join(OUT, name + '.png'), fullPage: full });
}
async function until(page, fn, what, ms = 90000) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (await fn()) return;
    await page.waitForTimeout(800);
  }
  throw new Error('timed out waiting for ' + what);
}
const api = (page, p, opts = {}) => page.evaluate(async ([p, o]) => {
  const h = { 'X-Shoebox': '1', 'Content-Type': 'application/json' };
  const lib = localStorage.getItem('sb-library'); // the library picked in the app
  if (lib && !/[?&]library=/.test(p)) h['X-Library'] = lib; // ?library= asks for another one
  const r = await fetch(p, { ...o, headers: h });
  return r.json();
}, [p, opts]);

const browser = await chromium.launch({ args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream'] });
try {
  // ---------- desktop ----------
  const desk = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const d = await desk.newPage();
  watch(d, 'desktop');
  d.setDefaultTimeout(20000);

  await d.goto(B + '/');
  await d.getByLabel('Setup code').waitFor();
  await shot(d, '01-setup');
  await d.getByLabel('Setup code').fill(CODE);
  await d.getByLabel('Username').fill('anna');
  await d.getByLabel('Your name').fill('Anna');
  await d.getByLabel('Password', { exact: false }).first().fill('a-long-password');
  await d.getByLabel('Password again').fill('a-long-password');
  await d.getByRole('button', { name: 'Create account' }).click();
  await d.getByText('Scan a document').waitFor();
  await shot(d, '02-home-empty');
  log('account created');

  // upload a photo of a letter and a PDF
  await d.locator('input[type=file][accept^="application/pdf"]').setInputFiles([LETTER_PNG, LETTER_PDF]);
  await until(d, async () => {
    const o = await api(d, '/api/overview');
    return o.inbox + o.filed >= 2 && o.busy === 0;
  }, 'two documents');
  await d.reload();
  await d.getByText('To review').waitFor();
  await shot(d, '03-home-review');
  log('uploads processed');

  // review: sender, tags, file it (the electricity bill first)
  await d.goto(B + '/review');
  await d.locator('a.doccard').first().waitFor();
  await shot(d, '04-review-list');
  const inbox = await api(d, '/api/docs?status=inbox');
  const bill = inbox.docs.find((x) => x.date === '2026-10-24');
  if (!bill) problems.push('review: no document with the date 24.10.2026 ' + JSON.stringify(inbox.docs.map((x) => [x.title, x.date])));
  await d.goto(B + '/review/' + (bill ? bill.id : inbox.docs[0].id));
  await d.getByLabel('Sender', { exact: true }).waitFor();
  await d.waitForTimeout(800);
  await shot(d, '05-review-item');
  const title = await d.getByLabel('Title', { exact: true }).inputValue();
  const date = await d.getByLabel('Document date', { exact: true }).inputValue();
  if (date !== '2026-10-24') problems.push(`review: date recognized as "${date}"`);
  await d.getByLabel('Title', { exact: true }).fill('Stromrechnung Oktober');
  await d.getByLabel('Sender', { exact: true }).fill('Stadtwerke Musterstadt');
  await d.locator('#rv-tags').fill('Strom');
  await d.locator('#rv-tags').press('Enter');
  await d.getByRole('button', { name: 'File it' }).click();
  await d.getByText(/Filed: 2026\/10\//).waitFor();
  log('filed', title, date);
  // the second letter, from the property management
  const billId = bill ? bill.id : inbox.docs[0].id;
  await d.waitForURL((u) => u.pathname !== '/review/' + billId);
  await d.waitForTimeout(800);
  if (await d.getByRole('button', { name: 'File it' }).count()) {
    await d.getByLabel('Sender', { exact: true }).fill('Hausverwaltung Beispiel');
    await d.getByRole('button', { name: 'File it' }).click();
    await d.getByText(/Filed:/).waitFor();
  }

  // a sorting rule
  await d.goto(B + '/settings/rules');
  await d.getByRole('button', { name: 'New rule' }).click();
  await d.getByLabel('Look for').fill('Stadtwerke Musterstadt');
  await d.getByLabel('Match').selectOption('exact');
  await d.getByLabel('Then set the sender').fill('Stadtwerke Musterstadt');
  await d.locator('#rule-tags').fill('Strom');
  await d.locator('#rule-tags').press('Enter');
  await d.getByRole('button', { name: 'Save rule' }).click();
  await d.getByText('Rule saved').waitFor();
  await d.getByLabel('Paste the text of a letter').fill('Stadtwerke Musterstadt GmbH\nRechnungsdatum 24.10.2026\nGesamtbetrag 84,20 EUR');
  await d.getByRole('button', { name: 'Check' }).click();
  await d.getByText(/84[.,]20/).first().waitFor();
  await shot(d, '06-settings-rules', true);

  // archive and search
  await d.goto(B + '/archive');
  await d.locator('a.doccard').first().waitFor();
  await shot(d, '07-archive');
  await d.getByLabel('Search', { exact: true }).fill('gesamtbetrag');
  await d.waitForTimeout(900);
  await d.locator('mark').first().waitFor();
  await shot(d, '08-archive-search');
  await d.locator('a.doccard').first().click();
  await d.getByRole('button', { name: 'Edit', exact: true }).waitFor();
  await d.waitForTimeout(1200);
  await shot(d, '09-document');

  // a PDF copied onto the "NAS" by hand, into the family library's folder
  const target = path.join(ARCHIVE, 'family', '2026', '01');
  fs.mkdirSync(target, { recursive: true });
  fs.copyFileSync(LETTER_PDF, path.join(target, 'Nebenkosten-Abrechnung.pdf'));
  const old = new Date(Date.now() - 60000);
  fs.utimesSync(path.join(target, 'Nebenkosten-Abrechnung.pdf'), old, old);
  // the copy has the same content as an uploaded file: it must be recognized as a duplicate, so make it unique
  fs.appendFileSync(path.join(target, 'Nebenkosten-Abrechnung.pdf'), '\n% copied by hand\n');
  fs.utimesSync(path.join(target, 'Nebenkosten-Abrechnung.pdf'), old, old);
  await d.goto(B + '/settings/storage');
  await d.getByRole('button', { name: 'Look through now' }).click();
  await until(d, async () => {
    const r = await api(d, '/api/docs?year=2026&month=01&library=1');
    return r.total === 1 && r.docs[0].source === 'folder' && r.docs[0].path === '2026/01/Nebenkosten-Abrechnung.pdf';
  }, 'the hand-copied file in the library (dated by its folder 2026/01)');
  await d.reload();
  await d.getByText('Shoebox can write here').first().waitFor();
  await shot(d, '10-settings-storage', true);
  log('folder watcher ok');

  // Paperless import against a stand-in API
  const mock = await startPaperless(LETTER_PDF);
  await d.goto(B + '/settings/import');
  await d.getByLabel('Paperless address').fill('http://127.0.0.1:18000');
  await d.getByLabel('API token').fill('test-token');
  await d.getByRole('button', { name: 'Connect and count' }).click();
  await d.getByText('matching rules', { exact: true }).waitFor();
  await d.getByRole('button', { name: 'Import everything' }).click();
  await until(d, async () => {
    const s = await api(d, '/api/import/status');
    return !s.running && s.finished;
  }, 'the import');
  const st = await api(d, '/api/import/status');
  if (st.done !== 3 || st.failed) problems.push(`import: ${JSON.stringify(st)}`);
  const imported = await api(d, '/api/docs?q=' + encodeURIComponent('Stromrechnung Juli'));
  const jul = imported.docs?.[0];
  if (!jul || jul.sender !== 'Stadtwerke Musterstadt' || !jul.tags.includes('type:Rechnung') || jul.fields?.Vertragsnummer !== 'V-4711' || !jul.path.startsWith('2026/07/')) {
    problems.push(`import: unexpected document ${JSON.stringify(jul)}`);
  }
  await d.reload();
  await d.getByText(/imported/).first().waitFor();
  await shot(d, '11-settings-import', true);
  // again: nothing new
  await api(d, '/api/import/paperless/start', { method: 'POST', body: JSON.stringify({ url: 'http://127.0.0.1:18000', token: 'test-token' }) });
  await until(d, async () => { const s = await api(d, '/api/import/status'); return !s.running && s.finished; }, 'the second import');
  const st2 = await api(d, '/api/import/status');
  if (st2.done !== 0 || st2.skipped !== 3) problems.push(`second import should skip everything: ${JSON.stringify(st2)}`);
  mock.close();
  log('paperless import ok');

  // tag colors
  await d.goto(B + '/settings/names');
  await d.getByRole('button', { name: 'Color of Strom' }).click();
  await d.getByRole('radio', { name: 'sky' }).click();
  await until(d, async () => (await api(d, '/api/tags')).find((t) => t.name === 'Strom')?.color === 'sky', 'the tag color');
  await d.getByRole('button', { name: 'Color of Strom' }).click();
  await d.waitForTimeout(300);
  await shot(d, '15-tag-colors', true);
  await d.getByRole('button', { name: 'Color of Strom' }).click();

  // mark the date on the page instead of typing it
  const billDoc = (await api(d, '/api/docs?q=' + encodeURIComponent('Stromrechnung Oktober'))).docs?.[0];
  await d.goto(B + '/doc/' + billDoc.id);
  await d.getByRole('button', { name: 'Edit', exact: true }).click();
  await d.getByLabel('Document date', { exact: true }).fill('');
  await d.getByRole('button', { name: 'Mark the date on the page' }).click();
  await d.getByRole('dialog', { name: /Mark the date/ }).waitFor();
  const words = await api(d, `/api/docs/${billDoc.id}/words/1`);
  const w = words.find((x) => /24\.10\.2026/.test(x.t));
  if (!w) problems.push('marker: the date is not among the words of page 1');
  else {
    const img = await d.locator('.marker .sheet img').boundingBox();
    const x0 = img.x + (w.x - 0.01) * img.width, y0 = img.y + (w.y - 0.01) * img.height;
    const x1 = img.x + (w.x + w.w + 0.01) * img.width, y1 = img.y + (w.y + w.h + 0.01) * img.height;
    await d.mouse.move(x0, y0);
    await d.mouse.down();
    await d.mouse.move(x1, y1, { steps: 8 });
    await d.mouse.up();
    await d.getByRole('button', { name: 'Use it' }).waitFor();
    await until(d, async () => await d.getByRole('button', { name: 'Use it' }).isEnabled(), 'the marked date', 10000);
    await shot(d, '16-marker');
    await d.getByRole('button', { name: 'Use it' }).click();
    const v = await d.getByLabel('Document date', { exact: true }).inputValue();
    if (v !== '2026-10-24') problems.push(`marker: date field is "${v}"`);
  }
  await d.getByRole('dialog', { name: /Mark the date/ }).waitFor({ state: 'detached' });
  await d.getByRole('button', { name: 'Cancel' }).click();
  log('marker ok');

  // stamps: "Eingang" burnt into the PDF, with the hash
  await d.goto(B + '/doc/' + billDoc.id);
  await d.getByRole('button', { name: 'Eingang', exact: true }).click();
  await d.getByRole('dialog', { name: /Stamp/ }).waitFor();
  await d.locator('.dlg .stamp').waitFor();
  await d.getByLabel('Note').fill('per Post');
  await d.waitForTimeout(500);
  await shot(d, '37-stamp');
  await d.getByRole('button', { name: 'Stamp it' }).click();
  await d.getByText('Stamped “Eingang”').waitFor();
  const stamped = await api(d, `/api/docs/${billDoc.id}`);
  if (stamped.stamps?.length !== 1 || !/EINGANG/.test(stamped.text) || stamped.doc.fields?.Eingang === undefined) {
    problems.push(`stamp: ${JSON.stringify({ stamps: stamped.stamps, fields: stamped.doc?.fields, hasText: /EINGANG/.test(stamped.text || '') })}`);
  }
  const w1 = await api(d, `/api/docs/${billDoc.id}/words/1`);
  if (!w1.some((w) => w.t === 'EINGANG')) problems.push('stamp: its words are not among the page words');
  // and "Paid", in English this time
  await d.getByRole('button', { name: 'Bezahlt', exact: true }).click();
  await d.locator('.dlg .stamp').waitFor();
  await d.waitForTimeout(300);
  const placed = await d.locator('.dlg .stamp').getAttribute('style');
  const sz = await api(d, `/api/docs/${billDoc.id}/pagesize/1`);
  log('second stamp placed at', placed, 'page', JSON.stringify(sz), 'words', w1.length, JSON.stringify(w1.filter((w) => w.x > 0.6 && w.y < 0.35)));
  if (await d.getByLabel('Note').inputValue()) problems.push('stamp: the second dialog kept the first one\'s note');
  await d.getByRole('radio', { name: /English/ }).click();
  await d.getByRole('button', { name: 'Stamp it' }).click();
  await d.getByText('Stamped “Paid”').waitFor();
  const paid = await api(d, `/api/docs/${billDoc.id}`);
  if (paid.stamps?.length !== 2 || !/PAID/.test(paid.text)) problems.push(`english stamp: ${JSON.stringify(paid.stamps)}`);
  else if (Math.abs(paid.stamps[0].y - paid.stamps[1].y) < 0.05 && Math.abs(paid.stamps[0].x - paid.stamps[1].x) < 0.2) problems.push(`the second stamp sits on the first: ${JSON.stringify(paid.stamps.map((s) => [s.x, s.y]))} placed ${placed} size ${JSON.stringify(sz)} words ${JSON.stringify(w1.filter((w) => w.x > 0.55 && w.y < 0.4))}`);
  await d.waitForTimeout(1500);
  await shot(d, '38-stamped');
  log('stamp ok');

  // drag and drop a PDF anywhere onto the page
  await d.goto(B + '/');
  await d.getByText('Scan a document').waitFor();
  const pdfB64 = Buffer.concat([fs.readFileSync(LETTER_PDF), Buffer.from('\n% dropped\n')]).toString('base64');
  const dt = await d.evaluateHandle((b64) => {
    const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
    const t = new DataTransfer();
    t.items.add(new File([bytes], 'Dropped-Brief.pdf', { type: 'application/pdf' }));
    return t;
  }, pdfB64);
  await d.dispatchEvent('main', 'dragenter', { dataTransfer: dt });
  await d.dispatchEvent('main', 'dragover', { dataTransfer: dt });
  await d.getByText('Drop to upload').waitFor();
  await shot(d, '39-drop');
  await d.dispatchEvent('main', 'drop', { dataTransfer: dt });
  await d.getByText(/Uploaded( into “[^”]+”)?\. Reading the text/).waitFor();
  await until(d, async () => (await api(d, '/api/jobs')).some((j) => j.name === 'Dropped-Brief.pdf' && (j.state === 'done' || j.state === 'failed')), 'the dropped file');
  const jobsNow = await api(d, '/api/jobs');
  if (!jobsNow.some((j) => j.name === 'Dropped-Brief.pdf' && j.state === 'done')) problems.push(`drop: ${JSON.stringify(jobsNow.map((j) => [j.name, j.state, j.error]))}`);
  log('drop ok');

  // the same letter once more, as a picture: read, named as a possible duplicate, compared and deleted
  const dropped = (await api(d, '/api/jobs')).find((j) => j.name === 'Dropped-Brief.pdf');
  await d.evaluate((id) => localStorage.setItem('sb-library', String(id)), dropped.library_id);
  await d.goto(B + '/');
  const picture = await d.evaluate(async (id) => { // a little smaller, like another scanner would
    const img = await createImageBitmap(await (await fetch(`/api/docs/${id}/page/1`)).blob());
    const c = new OffscreenCanvas(Math.round(img.width * 0.93), Math.round(img.height * 0.93));
    c.getContext('2d').drawImage(img, 0, 0, c.width, c.height);
    const bytes = new Uint8Array(await (await c.convertToBlob({ type: 'image/png' })).arrayBuffer());
    let s = ''; for (const x of bytes) s += String.fromCharCode(x);
    return btoa(s);
  }, dropped.doc_id);
  await d.locator('input[type="file"]').first().setInputFiles({ name: 'Second-scan.png', mimeType: 'image/png', buffer: Buffer.from(picture, 'base64') });
  const status = d.getByRole('group', { name: 'Uploads' });
  await status.getByText(/Uploading|Saving|Reading/).first().waitFor();
  await status.getByText('1 document read').waitFor({ timeout: 60000 });
  const again = (await api(d, '/api/jobs')).find((j) => j.name === 'Second-scan.png');
  await d.goto(`${B}/review/${again.doc_id}`);
  await d.getByText('Possible duplicate').waitFor();
  await d.getByRole('button', { name: 'Compare' }).click();
  await d.waitForTimeout(900);
  await shot(d, '39b-duplicate');
  await d.evaluate(() => { window.confirm = () => true; });
  await d.getByRole('region', { name: 'This one' }).getByRole('button', { name: 'Delete' }).click();
  await until(d, async () => !(await api(d, '/api/docs?status=inbox&limit=200')).docs.some((x) => x.id === again.doc_id), 'the duplicate deleted');
  log('status and duplicates ok');

  // statistics, a backup, rule suggestions, an API token
  await d.goto(B + '/stats');
  await d.getByRole('heading', { name: 'Statistics' }).waitFor();
  await d.waitForTimeout(600);
  await shot(d, '17-stats', true);
  await d.goto(B + '/settings/storage');
  await d.getByRole('button', { name: 'Back up now' }).click();
  await d.getByText(/Backup saved/).waitFor();
  if (!fs.readdirSync(path.join(ARCHIVE, '.shoebox-backup')).some((f) => f.endsWith('.db'))) problems.push('backup: no file in the archive folder');
  await shot(d, '18-backup', true);
  await d.goto(B + '/settings/api');
  await d.getByLabel('Name', { exact: false }).first().fill('Scanner im Büro');
  await d.getByRole('button', { name: 'Create token' }).click();
  const tokenValue = await d.getByLabel('New API token').inputValue();
  const viaToken = await fetch(B + '/api/docs?q=strom', { headers: { Authorization: 'Bearer ' + tokenValue } });
  if (viaToken.status !== 200 || !(await viaToken.json()).total) problems.push(`api token: ${viaToken.status}`);
  await shot(d, '19-api', true);
  log('stats, backup, api ok');

  // a letter: letterhead, draft with preview, PDF, finish into the archive
  await d.goto(B + '/settings/letterhead');
  await d.getByLabel('Name or company').fill('Beispiel Werkstatt');
  await d.getByLabel('Address').fill('Am Markt 3\n12345 Musterstadt');
  await d.getByLabel('Footer').fill('Musterbank\nIBAN DE00 0000 0000\n\nSteuernummer 12/345/67890');
  await d.getByRole('button', { name: 'Save', exact: true }).click();
  await d.getByText('Letterhead saved').waitFor();
  await shot(d, '40-letterhead', true);
  await d.goto(B + '/letters');
  await d.getByRole('button', { name: 'Write the first letter' }).click();
  await d.waitForURL(/\/letters\/\d+$/);
  const letterID = Number(d.url().split('/').pop());
  await d.getByLabel('Recipient').fill('Empfänger GmbH\nHauptstraße 1\n54321 Zielstadt');
  await d.getByLabel('Subject').fill('Kündigung der Mitgliedschaft');
  await d.getByLabel('Text', { exact: true }).fill('hiermit kündige ich meine Mitgliedschaft fristgerecht.\n\nBitte bestätigen Sie den Eingang.');
  await until(d, async () => (await api(d, `/api/letters/${letterID}`)).subject === 'Kündigung der Mitgliedschaft', 'the letter to save', 15000);
  await d.getByRole('img', { name: 'Page 1' }).waitFor();
  await d.waitForTimeout(1500);
  await shot(d, '41-letter-editor');
  const letterPDF = await d.evaluate(async (u) => { const r = await fetch(u); const b = new Uint8Array(await r.arrayBuffer()); return [r.status, r.headers.get('content-type'), String.fromCharCode(...b.slice(0, 5))]; },
    `/api/letters/${letterID}/pdf?library=${await d.evaluate(() => localStorage.getItem('sb-library'))}`);
  if (letterPDF[0] !== 200 || letterPDF[2] !== '%PDF-') problems.push(`letter pdf: ${letterPDF}`);
  await d.getByRole('button', { name: 'Finish', exact: true }).click();
  await d.getByRole('button', { name: 'Finish and file' }).click();
  await d.getByText('Finished and filed in the archive').waitFor();
  await d.getByRole('link', { name: 'In the archive' }).waitFor();
  const finished = await api(d, `/api/letters/${letterID}`);
  const filed = finished.doc_id ? (await api(d, `/api/docs/${finished.doc_id}`)).doc : null;
  if (!filed || filed.status !== 'filed' || !(filed.tags || []).some((t) => t === 'Sent' || t === 'Postausgang')) problems.push(`letter finish: ${JSON.stringify(filed)}`);
  const hits = await api(d, '/api/docs?q=Mitgliedschaft');
  if (!hits.total) problems.push('letter: the archived letter is not found by its text');
  await shot(d, '42-letter-finished');
  log('letters ok');

  // everyone has a private Home (scans and uploads went there) next to Family
  const libs0 = await api(d, '/api/libraries');
  if (libs0[0]?.name !== 'Home' || !libs0[0].home || libs0[1]?.name !== 'Family') problems.push(`libraries: ${JSON.stringify(libs0)}`);
  if (!fs.existsSync(path.join(ARCHIVE, 'home', 'anna', '2026', '10'))) problems.push('library: the filed upload is not in home/anna/2026/10');
  // a further library in its own folder, then switch to it and back
  const privDir = path.join(path.dirname(ARCHIVE), 'private');
  await d.goto(B + '/settings/libraries');
  await d.getByLabel('Name', { exact: true }).fill('Privat');
  await d.getByLabel('Folder on the server').fill(privDir);
  await d.getByRole('button', { name: 'Create library' }).click();
  await d.getByText('Library “Privat” created').waitFor();
  if (!fs.existsSync(privDir)) problems.push('library: folder not created');
  await shot(d, '35-libraries', true);
  await d.locator('aside button[aria-haspopup="listbox"]').click();
  await d.getByRole('option', { name: /Family/ }).waitFor();
  await shot(d, '35b-library-menu');
  await d.getByRole('option', { name: /Privat/ }).click();
  await d.goto(B + '/archive');
  await d.waitForTimeout(800);
  const privDocs = await api(d, '/api/docs');
  if (privDocs.total !== 0) problems.push(`library: the new library shows ${privDocs.total} documents`);
  await d.goto(B + '/');
  await d.getByText('Scan a document').waitFor();
  await shot(d, '36-library-private');
  await d.locator('aside button[aria-haspopup="listbox"]').click();
  await d.getByRole('option', { name: /Home/ }).click();
  await d.waitForTimeout(500);
  if ((await api(d, '/api/docs')).total < 3) problems.push('library: back in Home, the documents are missing');
  const someDoc = (await api(d, '/api/docs?limit=1')).docs[0];
  const pdfRes = await d.evaluate(async (id) => (await fetch(`/api/docs/${id}/pdf`, { headers: { 'X-Shoebox': '1' } })).status, someDoc.id);
  if (pdfRes !== 200) problems.push(`library: after the move the PDF answers ${pdfRes}`);
  // drag a card into the other library
  await d.goto(B + '/archive');
  const card = d.locator('a.doccard').first();
  const movedID = Number((await card.getAttribute('href')).split('/').pop());
  const cardBox = await card.boundingBox();
  await d.mouse.move(cardBox.x + cardBox.width / 2, cardBox.y + cardBox.height / 2);
  await d.mouse.down();
  await d.mouse.move(cardBox.x + cardBox.width / 2 + 30, cardBox.y + cardBox.height / 2 + 30, { steps: 5 });
  const moveTarget = d.getByRole('button', { name: 'Move to Privat' });
  await moveTarget.waitFor();
  await shot(d, '43-drag-to-library');
  await moveTarget.hover();
  await d.mouse.up();
  await d.getByText('Moved to “Privat”').waitFor();
  const movedDoc = (await api(d, `/api/docs/${movedID}`)).doc;
  const privId = (await api(d, '/api/libraries')).find((l) => l.name === 'Privat')?.id;
  if (!privId || movedDoc?.library_id !== privId || !fs.existsSync(path.join(path.dirname(ARCHIVE), 'private', movedDoc.path))) problems.push(`drag to library: ${JSON.stringify(movedDoc)}`);
  // and back without dragging (as on a phone): "Move to …" on the document
  await d.goto(B + `/doc/${movedID}`);
  await d.getByRole('button', { name: 'Move to …' }).click();
  await d.getByRole('button', { name: 'Move to Family' }).click();
  await d.getByText('Moved to “Family”').waitFor();
  const backDoc = (await api(d, `/api/docs/${movedID}`)).doc;
  if (backDoc?.library_id !== 1 || !fs.existsSync(path.join(ARCHIVE, 'family', backDoc.path))) problems.push(`move to library: ${JSON.stringify(backDoc)}`);
  log('libraries ok');

  // dragging a card is no upload, even though the browser lists its picture as a file
  await d.goto(B + '/archive');
  await d.locator('a.doccard').nth(1).waitFor();
  await d.evaluate(() => {
    const dt = new DataTransfer();
    dt.items.add(new File(['x'], 'thumb.jpg', { type: 'image/jpeg' }));
    document.querySelector('a.doccard').dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }));
    document.body.dispatchEvent(new DragEvent('dragenter', { bubbles: true, dataTransfer: dt }));
  });
  await d.waitForTimeout(300);
  if (await d.getByText('Drop to upload').count()) problems.push('drag: dragging a card opened the upload drop zone');
  await d.evaluate(() => document.querySelector('a.doccard').dispatchEvent(new DragEvent('dragend', { bubbles: true })));
  // on a wide screen a card opens next to the list (?doc=); ← / → go through the list in its order;
  // E edits; tags complete with Tab; Esc closes
  const ids = await d.locator('a.doccard').evaluateAll((as) => as.map((a) => a.getAttribute('href').split('/').pop()));
  const docParam = () => new URL(d.url()).searchParams.get('doc');
  await d.locator('a.doccard').first().click();
  await d.getByRole('link', { name: 'Open as a full page' }).waitFor();
  if (!d.url().includes('/archive') || docParam() !== ids[0]) problems.push(`pane: opened at ${d.url()}`);
  await d.getByRole('button', { name: 'Next document' }).waitFor();
  await d.waitForTimeout(800);
  await shot(d, '45-archive-pane');
  await d.keyboard.press('ArrowRight');
  await until(d, async () => docParam() === ids[1], 'the next document in the pane');
  await d.keyboard.press('ArrowLeft');
  await until(d, async () => docParam() === ids[0], 'the previous document in the pane');
  await d.waitForTimeout(500);
  await d.keyboard.press('e');
  await d.locator('#dv-tags').focus();
  await d.getByText('Often used:').waitFor();
  const onDoc = (await api(d, '/api/docs/' + ids[0])).doc.tags;
  const free = (await api(d, '/api/tags?suggest=1')).map((t) => t.name).find((t) => !onDoc.includes(t));
  if (free) {
    await d.locator('#dv-tags').fill(free.slice(0, 2));
    await d.keyboard.press('Tab');
    await d.getByRole('button', { name: `Remove tag ${free}` }).waitFor();
  } else problems.push('tags: no tag to suggest');
  await shot(d, '44-tag-suggestions');
  d.once('dialog', (dl) => dl.accept());
  await d.keyboard.press('Escape');
  await d.getByRole('button', { name: 'Edit', exact: true }).waitFor();
  await d.keyboard.press('Escape');
  await d.getByRole('link', { name: 'Open as a full page' }).waitFor({ state: 'detached' });
  if (docParam()) problems.push('pane: Esc did not close it');
  // or as a full page, as before
  await d.getByRole('button', { name: 'Open documents as a full page' }).click();
  await d.locator('a.doccard').first().click();
  await d.waitForURL((u) => u.pathname === '/doc/' + ids[0]);
  await d.getByRole('button', { name: 'Next document' }).waitFor();
  await d.keyboard.press('ArrowRight');
  await d.waitForURL((u) => u.pathname === '/doc/' + ids[1]);
  await d.goto(B + '/archive');
  await d.getByRole('button', { name: 'Open documents next to the list' }).click();
  log('keyboard and pane ok');

  // several tags at once: the documents with all of them
  const tagChips = d.locator('.filters .chips button.chip');
  await tagChips.nth(1).waitFor();
  const [t1, t2] = [await tagChips.nth(0).innerText(), await tagChips.nth(1).innerText()];
  await tagChips.nth(0).click();
  await tagChips.nth(1).click();
  await until(d, async () => new URL(d.url()).searchParams.get('tag')?.split(',').length === 2, 'two tags in the filter');
  const both = await api(d, '/api/docs?tag=' + encodeURIComponent(t1 + ',' + t2));
  await until(d, async () => (await d.locator('.status').innerText()).includes(`${both.total} document`), 'the count for two tags');
  await shot(d, '46-archive-two-tags');
  // choose several and download them as one ZIP
  await d.goto(B + '/archive');
  await d.getByRole('button', { name: 'Select', exact: true }).click();
  const cards = d.locator('a.doccard');
  await cards.nth(0).click();
  await cards.nth(2).click({ modifiers: ['Shift'] });
  await d.getByText('3 selected').waitFor();
  await shot(d, '47-archive-select');
  const [zipDl] = await Promise.all([d.waitForEvent('download'), d.getByRole('button', { name: 'Download ZIP' }).click()]);
  const zipBuf = fs.readFileSync(await zipDl.path());
  const zipEntries = zipBuf.toString('latin1').split('PK\x01\x02').length - 1;
  if (zipEntries !== 3) problems.push(`zip: ${zipEntries} files in ${zipDl.suggestedFilename()}`);
  // dragging one of the selected cards takes all of them along
  const picked3 = await cards.evaluateAll((as) => as.slice(0, 3).map((a) => Number(a.getAttribute('href').split('/').pop())));
  const box3 = await cards.nth(1).boundingBox();
  await d.mouse.move(box3.x + box3.width / 2, box3.y + box3.height / 2);
  await d.mouse.down();
  await d.mouse.move(box3.x + box3.width / 2 + 30, box3.y + box3.height / 2 + 30, { steps: 5 });
  await d.getByText('Move 3 documents to').waitFor();
  await d.getByRole('button', { name: 'Move to Privat' }).hover();
  await d.mouse.up();
  await d.getByText('Moved 3 documents to “Privat”').waitFor();
  // the counts in the library menu follow without reloading
  await until(d, async () => (await api(d, '/api/libraries')).find((l) => l.name === 'Privat')?.docs >= 3 &&
    (await d.evaluate(async () => { const b = document.querySelector('aside button[aria-haspopup="listbox"]'); b.click(); await new Promise((r) => setTimeout(r, 200));
      const t = [...document.querySelectorAll('[role="option"]')].find((o) => o.textContent.includes('Privat'))?.textContent || ''; b.click(); return /\b[3-9]\d*\s*$/.test(t.trim()); })), 'the library menu to count the moved documents');
  for (const id of picked3) {
    const m = (await api(d, `/api/docs/${id}`)).doc;
    if (m?.library_id !== privId) problems.push(`drag selected: document ${id} is in library ${m?.library_id}`);
  }
  // and back, the later steps look for them here
  const homeId = (await api(d, '/api/libraries')).find((l) => l.home)?.id;
  for (const id of picked3) await api(d, `/api/docs/${id}/move`, { method: 'POST', body: JSON.stringify({ library: homeId }) });
  await d.keyboard.press('Escape');
  await d.getByText('selected', { exact: false }).first().waitFor({ state: 'detached' });
  log('tags filter, select and zip ok');

  // one's own name
  await d.goto(B + '/settings/account');
  await d.locator('input[autocomplete="name"]').fill('Anna Beispiel');
  await d.getByRole('button', { name: 'Save', exact: true }).click();
  await d.getByText('Account saved').waitFor();
  if ((await api(d, '/api/me')).user?.name !== 'Anna Beispiel') problems.push('account: the name was not saved');

  // statistics: read in three formats, and sent by Shoebox to a server
  const prom = await d.evaluate(async () => (await fetch('/api/metrics')).text());
  if (!/shoebox_documents\{library="Family",status="filed"\} \d/.test(prom) || !prom.includes('library="Homes"')) problems.push('metrics: ' + prom.slice(0, 300));
  const mj = await api(d, '/api/metrics?format=json');
  if (!(mj.documents > 0) || !mj.libraries?.Family) problems.push('metrics json: ' + JSON.stringify(mj).slice(0, 300));
  const received = [];
  const sink = http.createServer((q, s) => { let b = ''; q.on('data', (c) => (b += c)); q.on('end', () => { received.push({ headers: q.headers, body: b }); s.end('ok'); }); });
  await new Promise((r) => sink.listen(18002, '127.0.0.1', r));
  await d.goto(B + '/settings/metrics');
  await d.getByText('Read by your server').waitFor();
  await d.getByRole('tab', { name: 'Home Assistant' }).click();
  await d.getByLabel('Address', { exact: false }).fill('http://127.0.0.1:18002/write');
  await d.getByLabel('Format').selectOption('influx');
  await d.getByLabel('Extra header', { exact: false }).fill('Authorization: Token e2e');
  await d.getByRole('button', { name: 'Save', exact: true }).click();
  await d.getByText(/Shoebox sends the numbers every/).waitFor();
  await d.getByRole('button', { name: 'Send now' }).click();
  await d.getByText('Sent. The server took it.').waitFor();
  await shot(d, '48-settings-metrics', true);
  const got = received.at(-1);
  if (!got || got.headers.authorization !== 'Token e2e' || !got.body.includes('shoebox_documents,library=Family,status=filed value=')) problems.push('metrics push: ' + JSON.stringify(got).slice(0, 300));
  sink.close();
  log('metrics ok');

  // the library menu: find one by typing, or make a new one from it
  await d.goto(B + '/archive');
  const libMenu = d.locator('aside button[aria-haspopup="listbox"]');
  await libMenu.click();
  await d.keyboard.type('priv');
  await d.getByRole('option', { name: /Privat/ }).waitFor();
  if (await d.getByRole('option', { name: /Family/ }).count()) problems.push('library menu: the search did not filter');
  await d.keyboard.press('Control+A');
  await d.keyboard.type('Belege 2026');
  await d.getByRole('option', { name: 'Create “Belege 2026”' }).waitFor();
  await shot(d, '49-library-menu-create');
  await d.keyboard.press('Enter');
  await d.getByText('Library “Belege 2026” created', { exact: false }).waitFor();
  await until(d, async () => (await libMenu.innerText()).includes('Belege 2026'), 'the new library picked');
  if (!fs.existsSync(path.join(ARCHIVE, 'belege-2026'))) problems.push('library menu: archive/belege-2026 not created');
  await libMenu.click();
  await d.keyboard.type('home');
  await d.keyboard.press('Enter');
  await until(d, async () => (await libMenu.innerText()).includes('Home'), 'back in Home');
  log('library menu ok');

  // a deadline: shows under "To do" on the start page until it is done; with .md files on, one lies next to the PDF
  await d.goto(B + '/settings/general');
  // the seasonal editions: one always on at a time, and off again
  {
    const mode = (n) => d.getByLabel(`${n} edition`);
    let before = null;
    for (const [n, effect] of [['Winter', 'snow'], ['Halloween', 'spooks'], ['Easter', 'eggs'], ['Start of summer', 'meadow'], ['New Year', 'fireworks']]) {
      await mode(n).selectOption('on');
      await d.locator(`canvas.${effect}`).waitFor();
      if (before && (await mode(before).inputValue()) !== 'auto') problems.push(`seasons: ${before} and ${n} both always on`);
      before = n;
    }
    if (await d.locator('canvas.spooks').count()) problems.push('seasons: bats at New Year');
    await mode('New Year').selectOption('off');
    await d.locator('canvas.fireworks').waitFor({ state: 'detached' });
    await mode('New Year').selectOption('auto');
    log('seasons ok');
  }
  await d.getByText('A .md file next to every filed PDF').click();
  await d.getByRole('button', { name: 'Save', exact: true }).first().click();
  await d.getByText('Saved').first().waitFor();
  const todoDoc = (await api(d, '/api/docs?limit=1')).docs[0];
  const inThree = new Date(Date.now() + 3 * 86400000).toISOString().slice(0, 10);
  await d.goto(B + '/doc/' + todoDoc.id);
  await d.getByRole('button', { name: 'Edit', exact: true }).click();
  await d.locator('#dv-due').fill(inThree);
  await d.locator('#dv-action').fill('Betrag überweisen');
  await d.locator('#dv-summary').fill('Abrechnung mit Nachzahlung.');
  await d.locator('#dv-keywords').fill('Kundennummer 4711, Zitronenfalter');
  await d.getByRole('button', { name: 'Save', exact: true }).click();
  await d.getByText('Abrechnung mit Nachzahlung.').waitFor();
  await d.getByText('Betrag überweisen', { exact: false }).first().waitFor();
  const todoNow = (await api(d, `/api/docs/${todoDoc.id}`)).doc;
  const homeDir = (await api(d, '/api/libraries')).find((l) => l.id === todoNow.library_id)?.path;
  const mdFile = path.join(homeDir, todoNow.path.replace(/\.pdf$/, '.md'));
  if (!fs.existsSync(mdFile) || !fs.readFileSync(mdFile, 'utf8').includes(`due: ${inThree}`)) problems.push(`sidecar: ${mdFile}`);
  if ((await api(d, '/api/docs?q=zitronenfalter')).total !== 1) problems.push('keywords: not found by the search');
  await d.goto(B + '/');
  await d.getByRole('region', { name: 'To do' }).getByText('Betrag überweisen').waitFor();
  await d.getByText('in 3 days').first().waitFor();
  await shot(d, '50-home-todo');
  await d.getByRole('button', { name: /Mark “Betrag überweisen” done/ }).click();
  await d.getByText(/^Done: /).waitFor();
  if ((await api(d, '/api/todo')).docs.some((x) => x.id === todoDoc.id)) problems.push('todo: still listed after "Done"');
  log('to do ok');

  // search by meaning: a stand-in embedding model that knows "Strom" and "Energie" belong together
  const topics = [['strom', 'energie', 'kwh'], ['miete', 'nebenkosten', 'wohnung'], ['steuer', 'finanzamt']];
  const embSrv = http.createServer((q, res) => {
    let b = '';
    q.on('data', (c) => (b += c));
    q.on('end', () => {
      const input = JSON.parse(b).input;
      const data = input.map((t, i) => ({ index: i, embedding: [...topics.map((ws) => ws.filter((w) => t.toLowerCase().includes(w)).length), 0.15] }));
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({ data }));
    });
  });
  await new Promise((r) => embSrv.listen(18003, '127.0.0.1', r));
  const setAI = async (ai) => {
    const cur = (await api(d, '/api/settings')).settings;
    await api(d, '/api/settings', { method: 'PUT', body: JSON.stringify({ ...cur, ai: { ...cur.ai, ...ai } }) });
  };
  await setAI({ enabled: true, base_url: 'http://127.0.0.1:18003', model: 'none', embed_model: 'stand-in' });
  await until(d, async () => { const st = await api(d, '/api/semantic'); return st.total > 0 && st.done === st.total; }, 'the documents to be indexed', 60000);
  await d.goto(B + '/archive?q=Energieversorger');
  await d.getByText('similar meaning').first().waitFor();
  const sem = await api(d, '/api/docs?sort=relevance&q=Energieversorger');
  if (!sem.docs.length || !sem.docs.every((x) => /strom/i.test(x.title + x.snippet))) problems.push('semantic: ' + JSON.stringify(sem.docs.map((x) => [x.title, x.why])));
  await shot(d, '51-archive-semantic');
  await setAI({ enabled: false, embed_model: '' });
  embSrv.close();
  log('semantic search ok');

  // asking the archive: a stand-in chat model that answers from the documents it is given
  const chatSrv = http.createServer((q, res) => {
    let b = '';
    q.on('data', (c) => (b += c));
    q.on('end', () => {
      const body = JSON.parse(b);
      const prompt = body.messages[0].content;
      const m = prompt.match(/\[1\] "([^"]+)"/);
      let content = m ? `Das steht in „${m[1]}“ [1].` : 'Dazu finde ich nichts.';
      // asked for a filter (with a schema): a sum over the electricity bills
      if (body.response_format) content = JSON.stringify({ aggregate: 'sum', words: 'Strom', tags: [], sender: '', from: '', to: '' });
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({ choices: [{ message: { content } }] }));
    });
  });
  await new Promise((r) => chatSrv.listen(18004, '127.0.0.1', r));
  await setAI({ enabled: true, base_url: 'http://127.0.0.1:18004', model: 'stand-in', embed_model: '' });
  await d.goto(B + '/');
  await d.getByRole('link', { name: 'Ask' }).waitFor();
  await d.getByLabel('Search documents').fill('Was kostet der Strom?');
  await d.getByLabel('Search documents').press('Enter');
  await d.waitForURL((u) => u.pathname === '/ask');
  await d.locator('.answer a.cite').first().waitFor();
  const cited = await d.locator('.sources li a').first().getAttribute('href');
  if (!/^\/doc\/\d+$/.test(cited || '')) problems.push('ask: no source link ' + cited);
  await shot(d, '52-ask');
  // a sum: worked out by Shoebox over every matching document
  await d.locator('#ask-q').fill('Wie viel haben wir insgesamt für Strom bezahlt?');
  await d.locator('#ask-q').press('Enter');
  await d.locator('.calc .figure strong').nth(1).waitFor(); // the first question ("Was kostet …") has a sum too
  const strom = (await api(d, '/api/docs?q=stromrechnung&limit=50')).docs.filter((x) => /strom/i.test(x.title));
  const wantSum = strom.reduce((n, x) => n + (x.amount_cents || 0), 0);
  const shownSum = await d.locator('.calc .figure strong').last().innerText();
  if (!shownSum.replace(/[^\d]/g, '').endsWith(String(wantSum))) problems.push(`sum: shows ${shownSum}, the archive says ${wantSum} cents`);
  await d.locator('.calc summary').last().click();
  await shot(d, '53-ask-sum');
  await setAI({ enabled: false });
  chatSrv.close();
  log('ask ok');

  // sharing a document: the system's share sheet gets the PDF (a stand-in here)
  const sh = await desk.newPage();
  await sh.addInitScript(() => {
    navigator.canShare = () => true;
    navigator.share = async (data) => { window.__shared = data.files.map((f) => [f.name, f.size, f.type]); };
  });
  await sh.goto(B + '/doc/' + todoDoc.id);
  await sh.getByRole('button', { name: 'Share' }).click();
  await until(sh, async () => !!(await sh.evaluate(() => window.__shared)), 'the share sheet');
  const shared = await sh.evaluate(() => window.__shared);
  if (shared.length !== 1 || !shared[0][0].endsWith('.pdf') || shared[0][1] < 1000 || shared[0][2] !== 'application/pdf') problems.push('share: ' + JSON.stringify(shared));
  await sh.close();
  log('share ok');

  for (const tab of ['general', 'account', 'ocr', 'names', 'users', 'rules', 'updates']) {
    await d.goto(B + '/settings/' + tab);
    await d.waitForTimeout(700);
    await shot(d, `12-settings-${tab}`, true);
  }

  // dark mode
  await d.emulateMedia({ colorScheme: 'dark' });
  await d.goto(B + '/archive');
  await d.locator('a.doccard').first().waitFor();
  await shot(d, '13-archive-dark');
  await d.goto(B + '/');
  await shot(d, '14-home-dark');
  await d.emulateMedia({ colorScheme: 'light' });

  // ---------- phone ----------
  const phone = await browser.newContext({
    viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true,
    storageState: await desk.storageState(), permissions: ['camera'],
  });
  const p = await phone.newPage();
  watch(p, 'phone');
  p.setDefaultTimeout(20000);
  await p.goto(B + '/');
  await p.getByText('Scan a document').waitFor();
  await shot(p, '20-phone-home');
  await p.goto(B + '/archive?q=strom');
  await p.locator('a.doccard').first().waitFor();
  await shot(p, '21-phone-archive');
  await p.getByRole('button', { name: 'Filter', exact: true }).click();
  await p.waitForTimeout(400);
  await shot(p, '22-phone-filters');
  await p.goto(B + '/archive');
  await p.locator('a.doccard').first().click();
  await p.getByRole('button', { name: 'Edit', exact: true }).waitFor();
  await p.waitForTimeout(1200);
  await shot(p, '23-phone-document');
  await p.goto(B + '/settings/ocr');
  await p.waitForTimeout(600);
  await shot(p, '24-phone-settings');

  // scanning with the (fake) camera, taking the photos by hand
  await p.evaluate(() => localStorage.setItem('sb-autoshot', 'off'));
  await p.goto(B + '/scan');
  await p.locator('video').waitFor();
  await p.waitForFunction(() => document.querySelector('video')?.videoWidth > 0);
  await p.waitForTimeout(800);
  await shot(p, '25-phone-scan-camera');
  await p.getByRole('button', { name: 'Take photo' }).click();
  await p.getByText('Adjust the corners').waitFor();
  await shot(p, '26-phone-scan-crop');
  // move a corner
  const h = p.locator('circle.handle').first();
  const box = await h.boundingBox();
  await p.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await p.mouse.down();
  await p.mouse.move(box.x + 30, box.y + 40, { steps: 5 });
  // a magnifier above the finger, away from the hand: left of it for the right hand …
  const lp = await p.locator('canvas.loupe').boundingBox();
  // (at a corner on the left there is no room beside it: then right above the finger)
  if (!lp || lp.y + lp.height > box.y + 40 || (lp.x > 8 && lp.x + lp.width > box.x + 30)) problems.push(`loupe (right hand): ${JSON.stringify(lp)} for a finger at ${box.x + 30},${box.y + 40}`);
  await shot(p, '26b-phone-scan-loupe');
  await p.mouse.up();
  if (await p.locator('canvas.loupe').count()) problems.push('loupe: still there after letting go');
  // … right of it for the left hand
  await p.getByRole('button', { name: /Magnifier for the right hand/ }).click();
  const h2 = p.locator('circle.handle').nth(1);
  const box2 = await h2.boundingBox();
  await p.mouse.move(box2.x + box2.width / 2, box2.y + box2.height / 2);
  await p.mouse.down();
  await p.mouse.move(box2.x + box2.width / 2 - 20, box2.y + box2.height / 2 + 120, { steps: 5 });
  const lp2 = await p.locator('canvas.loupe').boundingBox();
  const fx = box2.x + box2.width / 2 - 20, fy = box2.y + box2.height / 2 + 120;
  if (!lp2 || lp2.y + lp2.height > fy || (lp2.x < fx && lp2.x + lp2.width < 390 - 8)) problems.push(`loupe (left hand): ${JSON.stringify(lp2)} for a finger at ${fx},${fy}`);
  await p.mouse.up();
  await p.getByRole('button', { name: /Magnifier for the left hand/ }).click();
  await p.getByRole('button', { name: 'Use page' }).click();
  await p.locator('.strip .pg').first().waitFor();
  await p.getByRole('button', { name: 'Take photo' }).click();
  await p.getByRole('button', { name: 'Use page' }).click();
  await until(p, async () => (await p.locator('.strip .pg').count()) === 2, 'two pages');
  await shot(p, '27-phone-scan-pages');
  // tapping a page shows it; removing happens there
  await p.getByRole('button', { name: 'Show page 2' }).click();
  await p.getByRole('dialog', { name: 'Page 2 of 2' }).waitFor();
  await shot(p, '27b-phone-scan-page-preview');
  await p.getByRole('button', { name: 'Keep' }).click();
  await p.getByRole('dialog').waitFor({ state: 'detached' });
  if ((await p.locator('.strip .pg').count()) !== 2) problems.push('scan: the preview removed a page');
  // adjust the corners of a page that was already taken (it was straightened in the background)
  await p.getByRole('button', { name: 'Show page 1' }).click();
  await p.getByRole('button', { name: 'Adjust corners' }).click();
  await p.getByText('Adjust the corners of page 1').waitFor();
  await p.getByRole('button', { name: 'Use page' }).click();
  await p.getByRole('dialog', { name: 'Page 1 of 2' }).waitFor();
  await p.locator('.preview-page img').waitFor();
  await p.getByRole('button', { name: 'Keep' }).click();
  await p.getByRole('button', { name: 'Take photo' }).click();
  await p.getByRole('button', { name: 'Use page' }).click();
  await until(p, async () => (await p.locator('.strip .pg').count()) === 3, 'three pages');
  await p.getByRole('button', { name: 'Show page 3' }).click();
  await p.getByRole('button', { name: 'Remove page' }).click();
  await p.getByRole('dialog', { name: 'Page 2 of 2' }).waitFor();
  await p.getByRole('button', { name: 'Back to the camera' }).click();
  await until(p, async () => (await p.locator('.strip .pg').count()) === 2, 'two pages again');
  await p.getByRole('button', { name: /Done/ }).click();
  await p.getByText(/Scan sent \(2 pages\)/).waitFor();
  await until(p, async () => {
    const jobs = await api(p, '/api/jobs');
    const scan = jobs.find((j) => j.kind === 'scan');
    return scan && (scan.state === 'done' || scan.state === 'failed');
  }, 'the scan job');
  const scanJob = (await api(p, '/api/jobs')).find((j) => j.kind === 'scan');
  if (scanJob.state !== 'done') problems.push(`scan job: ${JSON.stringify(scanJob)}`);
  const scanned = await api(p, `/api/docs/${scanJob.doc_id}`);
  if (scanned.doc?.pages !== 2) problems.push(`scan: expected 2 pages, got ${scanned.doc?.pages}`);
  await p.goto(B + `/review/${scanJob.doc_id}`);
  await p.getByLabel('Sender', { exact: true }).waitFor();
  await p.waitForTimeout(1200);
  await shot(p, '28-phone-review');
  log('scan ok');

  // change the pages afterwards: turn the first, swap them (desktop)
  await d.goto(B + `/doc/${scanJob.doc_id}`);
  await d.getByRole('button', { name: 'Edit pages' }).click();
  await d.getByRole('dialog', { name: 'Edit pages' }).waitFor();
  await d.getByRole('button', { name: 'Turn page 1' }).click();
  await d.getByRole('button', { name: 'Move page 1 later' }).click();
  await d.waitForTimeout(500);
  await shot(d, '31-page-editor');
  await d.getByRole('button', { name: 'Crop page 2' }).click();
  await d.getByRole('button', { name: 'Crop', exact: true }).waitFor();
  await d.waitForTimeout(400);
  await shot(d, '32-page-crop');
  await d.getByRole('button', { name: 'Crop', exact: true }).click();
  await d.getByRole('button', { name: 'Save pages' }).click();
  await d.getByText('Pages saved').waitFor();
  const edited = await api(d, `/api/docs/${scanJob.doc_id}`);
  if (edited.doc?.pages !== 2) problems.push(`page editor: ${edited.doc?.pages} pages after saving`);
  log('page editor ok');

  // without HTTPS the camera app is used instead (simulated: no getUserMedia)
  const plain = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, storageState: await desk.storageState() });
  const q = await plain.newPage();
  await q.addInitScript(() => { Object.defineProperty(window, 'isSecureContext', { value: false }); });
  await q.goto(B + '/scan');
  await q.getByRole('button', { name: 'Take a photo' }).waitFor();
  await shot(q, '29-phone-scan-no-https');
  await q.locator('input[capture]').setInputFiles(LETTER_PNG);
  await q.getByText('Adjust the corners').waitFor();
  await shot(q, '30-phone-scan-photo-crop');

  // passkeys: a virtual authenticator; WebAuthn needs a host name, so use localhost
  const L = B.replace('127.0.0.1', 'localhost');
  const pk = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const k = await pk.newPage();
  watch(k, 'passkey');
  k.setDefaultTimeout(20000);
  const cdp = await pk.newCDPSession(k);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
  await k.goto(L + '/');
  await k.getByLabel('Username').fill('anna');
  await k.getByLabel('Password').fill('a-long-password');
  await k.getByRole('button', { name: 'Sign in', exact: true }).click();
  await k.locator('a[href="/archive"]').first().waitFor();
  await k.goto(L + '/settings/account');
  await k.getByLabel('Name of this device').fill('Test laptop');
  await k.getByRole('button', { name: 'Add a passkey' }).click();
  await k.getByText('Passkey added').waitFor();
  await k.getByText('Test laptop').waitFor();
  await shot(k, '33-passkeys');
  await k.goto(L + '/settings/general');
  await k.getByRole('button', { name: 'Sign out' }).click();
  await k.getByRole('button', { name: 'Sign in with a passkey' }).click();
  await k.locator('a[href="/archive"]').first().waitFor();
  const me = await api(k, '/api/me');
  if (me.user?.username !== 'anna') problems.push(`passkey sign-in: ${JSON.stringify(me)}`);
  await shot(k, '34-login-passkey');
  log('passkeys ok');

  // PWA basics
  const manifest = await (await fetch(B + '/manifest.webmanifest')).json();
  if (manifest.display !== 'standalone') problems.push('manifest');
  const sw = await fetch(B + '/sw.js');
  if (!sw.ok) problems.push('service worker missing');
} catch (e) {
  problems.push('FAILED: ' + (e.stack || e.message));
  try { await lastPage?.screenshot({ path: path.join(OUT, '99-failure.png') }); } catch {}
} finally {
  await browser.close();
}

fs.writeFileSync(path.join(OUT, 'report.txt'), problems.length ? problems.join('\n') : 'ok');
if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('e2e ok');
process.exit(0);
