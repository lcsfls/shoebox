// Makes the README's screenshots (docs/*.png) with a made-up household:
// starts a fresh server, writes the letters, files them and takes the pictures.
//   go build -ldflags "-X main.version=demo" -o /tmp/shoebox . && cd e2e && SB_BIN=/tmp/shoebox node screenshots.mjs
import { chromium } from 'playwright';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const PORT = 8097, B = `http://127.0.0.1:${PORT}`;
const DOCS = path.resolve('../docs');
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'shoebox-demo-'));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// ---------- the household's letters: everyone in them is invented ----------
const L = {
  sw: { name: 'Stadtwerke Musterstadt', addr: 'Hauptstraße 1 · 12345 Musterstadt', color: '#0b6e99', mark: '☀' },
  tel: { name: 'Fonetta Mobilfunk', addr: 'Funkweg 8 · 54321 Beispielstadt', color: '#b0246a', mark: '◉' },
  vers: { name: 'Nordlicht Versicherung', addr: 'Am Hafen 12 · 20999 Nordstadt', color: '#1f4e8c', mark: '✦' },
  haus: { name: 'Hausverwaltung Beispiel', addr: 'Am Markt 5 · 12345 Musterstadt', color: '#5a6b3b', mark: '⌂' },
  fa: { name: 'Finanzamt Musterstadt', addr: 'Behördenplatz 2 · 12345 Musterstadt', color: '#333333', mark: '§' },
  kita: { name: 'Kita Sonnenblume', addr: 'Wiesenweg 3 · 12345 Musterstadt', color: '#c98a00', mark: '✿' },
  mk: { name: 'Elektro Mustermann', addr: 'Industriestraße 44 · 12345 Musterstadt', color: '#c0392b', mark: '⚡' },
  zahn: { name: 'Zahnarztpraxis Dr. Muster', addr: 'Lindenallee 9 · 12345 Musterstadt', color: '#2a8c82', mark: '✚' },
};
const eur = (c) => (c / 100).toFixed(2).replace('.', ',').replace(/\B(?=(\d{3})+(?!\d))/g, '.') + ' €';
const de = (d) => d.split('-').reverse().join('.');
// from, date, title, tags, rows [text, cents], total label, extra text, more fields
const power = (date, month, a) => ['sw', date, `Stromrechnung ${month}`, ['Strom', 'Rechnung'], [['Arbeitspreis', a], ['Grundpreis', 1290]], 'Gesamtbetrag', `Ihr Verbrauch im ${month} liegt im üblichen Rahmen. Den Betrag buchen wir in den nächsten Tagen von Ihrem Konto ab.`];
const filed = [
  ['haus', '2026-03-15', 'Nebenkostenabrechnung 2025', ['Wohnung', 'Rechnung'], [['Heizung', 64000], ['Wasser', 18040], ['Hausmeister', 9600], ['Vorauszahlungen', -70400]], 'Nachzahlung', 'Bitte überweisen Sie die Nachzahlung innerhalb von vier Wochen.'],
  ['fa', '2026-05-06', 'Einkommensteuerbescheid 2025', ['Steuer'], [['Festgesetzte Steuer', 611200], ['Bereits gezahlt', 659000]], 'Erstattung', 'Der Bescheid ergeht nach § 164 Abgabenordnung unter dem Vorbehalt der Nachprüfung.', { cents: 47800 }],
  ['mk', '2026-06-20', 'Kühlschrank, Rechnung und Garantie', ['Garantie', 'Rechnung'], [['Kühl-Gefrier-Kombination KG 300', 64900], ['Lieferung', 2900]], 'Gesamtbetrag', 'Auf das Gerät geben wir fünf Jahre Garantie ab Kaufdatum. Bitte bewahren Sie diese Rechnung auf.'],
  power('2026-07-24', 'Juli', 5620),
  ['tel', '2026-08-03', 'Mobilfunkvertrag Tarif M', ['Vertrag'], [['Tarif M, 20 GB, monatlich', 1499]], 'Monatlich', 'Der Vertrag läuft 24 Monate und endet am 02.08.2028, wenn Sie bis einen Monat vorher kündigen.'],
  power('2026-08-24', 'August', 5480),
  ['kita', '2026-09-01', 'Elternbeitrag 2026/27', ['Familie'], [['Betreuung 35 Stunden', 18600], ['Mittagessen', 6500]], 'Monatlich', 'Wir freuen uns auf ein neues Kita-Jahr mit vielen kleinen Entdeckungen.'],
  power('2026-09-24', 'September', 5990),
  ['vers', '2026-10-02', 'Beitragsrechnung Hausrat', ['Versicherung', 'Rechnung'], [['Hausratversicherung, Jahresbeitrag', 11840], ['Versicherungsteuer', 2250]], 'Gesamtbetrag', 'Bitte überweisen Sie den Beitrag bis zum 06.11.2026.', { due: '2026-11-06', action: 'Jahresbeitrag überweisen' }],
  ['zahn', '2026-10-08', 'Heil- und Kostenplan', ['Gesundheit'], [['Keramikinlay', 38000], ['Labor', 9400]], 'Voraussichtlich', 'Bitte reichen Sie den Plan vor der Behandlung bei Ihrer Krankenkasse ein.', { due: '2026-11-20', action: 'Plan bei der Krankenkasse einreichen' }],
];
const waiting = [
  ['vers', '2026-10-21', 'Kfz-Versicherung 2027', [], [['Haftpflicht', 31260], ['Teilkasko', 9880]], 'Jahresbeitrag', 'Ihr neuer Beitrag gilt ab dem 01.01.2027.'],
  power('2026-10-24', 'Oktober', 6230),
];
const total = ([, , , , rows]) => rows.reduce((n, r) => n + r[1], 0);
function letter(d) {
  const [from, date, title, , rows, label, text, more] = d, s = L[from];
  return `<!doctype html><meta charset="utf-8"><style>
    @page { size: A4; margin: 0 } body { margin: 0; width: 210mm; height: 296mm; box-sizing: border-box; padding: 18mm 22mm; font: 11.5pt/1.55 Inter, sans-serif; color: #222; position: relative; background: #fff }
    .head { display: flex; justify-content: space-between; border-bottom: 2.5pt solid ${s.color}; padding-bottom: 5mm; color: ${s.color} } .head b { font-size: 19pt } .head i { font: 30pt/1 "DejaVu Sans"; }
    .small { font-size: 8.5pt; color: #777 } .to { margin: 14mm 0 12mm } .date { float: right } h1 { font-size: 14.5pt; margin: 0 0 7mm } table { width: 100%; border-collapse: collapse; margin: 8mm 0 }
    td { padding: 2.6mm 0; border-bottom: .5pt solid #ccc } td + td { text-align: right } .sum td { font-weight: 700; border-bottom: 1.5pt solid ${s.color} } .foot { position: absolute; left: 22mm; right: 22mm; bottom: 12mm; border-top: .5pt solid #ccc; padding-top: 3mm }
  </style><div class="head"><b>${s.name}</b><i>${s.mark}</i></div>
  <div class="to"><div class="small">${s.name} · ${s.addr}</div>Anna Beispiel<br>Gartenweg 3<br>12345 Musterstadt</div>
  <div class="date">Datum: ${de(date)}</div><h1>${title}</h1><p>Guten Tag Anna Beispiel,</p><p>hiermit erhalten Sie die folgende Aufstellung.</p>
  <table>${rows.map(([t, c]) => `<tr><td>${t}</td><td>${eur(c)}</td></tr>`).join('')}<tr class="sum"><td>${label}</td><td>${eur(more?.cents ?? total(d))}</td></tr></table>
  <p>${text}</p><p style="margin-top:9mm">Mit freundlichen Grüßen<br>${s.name}</p><div class="foot small">${s.name} · ${s.addr} · Kundennummer 4711-${date.slice(5, 7)}</div>`;
}

let server, browser;
try {
  // ---------- a letter on the table, for the camera ----------
  browser = await chromium.launch();
  const press = await browser.newPage({ viewport: { width: 794, height: 1122 } });
  const pdfs = [];
  for (const [i, d] of [...filed, ...waiting].entries()) {
    await press.setContent(letter(d));
    const f = path.join(tmp, d[2].replace(/[ ,/]+/g, '-') + '.pdf');
    await press.pdf({ path: f, preferCSSPageSize: true, printBackground: true });
    pdfs.push(f);
  }
  const page1 = (await press.screenshot({ type: 'jpeg', quality: 90 })).toString('base64');
  await press.setViewportSize({ width: 1080, height: 1440 });
  await press.setContent(`<body style="margin:0;height:100vh;display:grid;place-items:center;perspective:2600px;background:repeating-linear-gradient(93deg,#0000 0 170px,#0003 171px 173px),repeating-linear-gradient(90.5deg,#ffffff08 0 3px,#0000 3px 11px),linear-gradient(120deg,#6d4a2f,#4b3120)">
    <img src="data:image/jpeg;base64,${page1}" style="width:800px;transform:rotateX(16deg) rotateZ(-5deg);box-shadow:0 14px 40px #000a"></body>`);
  await press.waitForTimeout(300);
  const camera = path.join(tmp, 'table.mjpeg');
  await press.screenshot({ path: camera, type: 'jpeg', quality: 92 });
  await browser.close();

  // ---------- the server ----------
  const archive = process.env.SB_ARCHIVE || path.join(tmp, 'archive');
  let out = '';
  server = spawn(process.env.SB_BIN, { env: { ...process.env, SB_DATA: process.env.SB_DATA || path.join(tmp, 'data'), SB_ARCHIVE: archive, SB_LISTEN: `127.0.0.1:${PORT}` } });
  server.stdout.on('data', (b) => (out += b)); server.stderr.on('data', (b) => (out += b));
  for (let i = 0; !/setup code: \w+/.test(out); i++) { if (i > 60) throw new Error('no server: ' + out); await sleep(250); }

  browser = await chromium.launch({ args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', `--use-file-for-fake-video-capture=${camera}`] });
  const context = async (opts, state) => {
    const c = await browser.newContext({ deviceScaleFactor: 2, locale: 'en-GB', storageState: state, ...opts });
    const p = await c.newPage();
    p.setDefaultTimeout(30000);
    p.on('pageerror', (e) => { throw e; });
    return p;
  };
  const shot = async (p, name, opts = {}) => { await p.waitForTimeout(900); await p.screenshot({ path: path.join(DOCS, name), ...opts }); console.log('·', name); };
  const desktop = { viewport: { width: 1440, height: 900 } };

  const d = await context(desktop);
  await d.clock.setFixedTime(new Date('2026-10-26T10:00:00'));
  await d.goto(B);
  await d.getByLabel('Setup code').fill(out.match(/setup code: (\w+)/)[1]);
  await d.getByLabel('Username').fill('anna');
  await d.getByLabel('Your name').fill('Anna Beispiel');
  await d.getByLabel('Password', { exact: false }).first().fill('a-long-password');
  await d.getByLabel('Password again').fill('a-long-password');
  await d.getByRole('button', { name: 'Create account' }).click();
  await d.getByText('Scan a document').waitFor();
  // the everyday look first; into the Family library
  await d.evaluate(() => { localStorage.setItem('sb-library', '1'); localStorage.setItem('sb-season', '{"mode":"off","halloween":"off"}'); });

  const call = (method, p, body) => d.evaluate(async ([method, p, body]) => {
    const r = await fetch(p, { method, headers: { 'X-Shoebox': '1', 'X-Library': '1', 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
    const j = await r.json();
    if (!r.ok) throw new Error(`${method} ${p}: ${JSON.stringify(j)}`);
    return j;
  }, [method, p, body]);
  async function upload(file) {
    const { jobs: [id] } = await d.evaluate(async ([name, b64]) => {
      const fd = new FormData();
      fd.append('files', new Blob([Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))], { type: 'application/pdf' }), name);
      return (await fetch('/api/upload?library=1', { method: 'POST', headers: { 'X-Shoebox': '1' }, body: fd })).json();
    }, [path.basename(file), fs.readFileSync(file).toString('base64')]);
    for (let i = 0; i < 500; i++) {
      const j = (await call('GET', '/api/jobs')).find((j) => j.id === id);
      if (j?.state === 'done') return j.doc_id;
      if (j?.state === 'failed') throw new Error(JSON.stringify(j));
      await sleep(200);
    }
    throw new Error('the upload did not finish');
  }
  const todo = [];
  for (const [i, x] of filed.entries()) {
    const id = await upload(pdfs[i]), { cents, ...more } = x[7] || {};
    await call('POST', `/api/docs/${id}/file`, { title: x[2], sender: L[x[0]].name, date: x[1], tags: x[3], amount_cents: cents ?? total(x), ...more });
    if (more.due) todo.push(id);
  }
  const colors = { Strom: 'amber', Rechnung: 'sky', Steuer: 'rose', Vertrag: 'plum', Garantie: 'moss', Versicherung: 'teal', Familie: 'clay', Gesundheit: 'olive', Wohnung: 'sand' };
  for (const t of await call('GET', '/api/tags')) if (colors[t.name]) await call('PATCH', `/api/tags/${t.id}`, { color: colors[t.name] });
  let review;
  for (const f of pdfs.slice(filed.length)) review = await upload(f);

  // ---------- desktop ----------
  const only = process.env.SEASONS?.split(','); // just some of the seasons
  await d.goto(B + '/');
  await d.getByText('Recently filed').waitFor();
  await shot(d, 'home.png');
  await d.goto(`${B}/review/${review}`);
  await d.getByLabel('Sender', { exact: true }).waitFor();
  await shot(d, 'review.png');
  await d.goto(B + '/settings/storage');
  await shot(d, 'storage.png', { fullPage: true });
  await d.emulateMedia({ colorScheme: 'dark' });
  await d.goto(B + '/archive');
  await d.locator('a.doccard').first().waitFor();
  await shot(d, 'archive-dark.png');
  const state = await d.context().storageState();

  // ---------- the seasonal editions, sped up ----------
  for (const [name, date, colorScheme, wait] of [['newyear', '2026-12-31T23:30:00', 'dark', 2300], ['easter', '2027-03-28T10:00:00', 'light', 0], ['summer', '2027-06-21T15:00:00', 'light', 11000], ['halloween', '2026-10-30T19:00:00', 'light', 6300], ['winter', '2026-12-24T17:00:00', 'dark', 22000]]) {
    if (only && !only.includes(name)) continue;
    const at = new Date(date);
    for (const [n, id] of todo.entries()) await call('PATCH', `/api/docs/${id}`, { due: new Date(+at + (8 + n * 17) * 864e5).toISOString().slice(0, 10) });
    const s = await context({ viewport: { width: 1280, height: 800 }, colorScheme }, state);
    await s.clock.setFixedTime(at);
    await s.addInitScript(() => { localStorage.removeItem('sb-season'); localStorage.setItem('sb-snow-rate', '14'); localStorage.setItem('sb-spook-rate', '40'); localStorage.setItem('sb-season-rate', '30'); });
    await s.goto(B + '/');
    await s.getByText('Recently filed').waitFor();
    await s.waitForTimeout(wait);
    const r = await s.locator('form.search').boundingBox();
    const sweep = async (from, to, y) => { for (let x = from; x < to; x += 5) { await s.mouse.move(r.x + r.width * x / 100, y); await s.waitForTimeout(60); } };
    if (name === 'winter') await sweep(3, 62, r.y - 6);
    if (name === 'summer') await sweep(50, 95, r.y - 8);
    if (name === 'easter') { await s.waitForTimeout(21500); await sweep(2, 32, r.y - 7); }
    await s.locator('.buddy').click({ force: true });
    if (name === 'newyear') for (const [x, y, ms] of [[0.62, 0.3, 500], [0.9, 0.42, 350], [0.72, 0.72, 0]]) { await s.locator('.page').first().dispatchEvent('pointerdown', { clientX: 1280 * x, clientY: 800 * y }); await s.waitForTimeout(ms); }
    await shot(s, `season-${name}.png`);
    await s.context().close();
  }
  // ---------- the same letter, scanned once more ----------
  if (!only || only.includes('duplicate')) {
    await d.emulateMedia({ colorScheme: 'light' });
    await d.goto(B + '/archive?q=hausrat');
    const first = await d.evaluate(async () => (await (await fetch('/api/docs?q=Hausrat', { headers: { 'X-Library': '1' } })).json()).docs[0].id);
    const scan = path.join(tmp, 'scan.png');
    const page = await d.evaluate(async (id) => new Promise(async (done) => { const r = new FileReader(); r.onload = () => done(r.result); r.readAsDataURL(await (await fetch(`/api/docs/${id}/page/1`)).blob()); }), first);
    const paper = await context({ viewport: { width: 794, height: 1123 } });
    await paper.setContent(`<style>body { margin: 0; background: #e9e6e0; overflow: hidden } img { width: 794px; height: 1123px; display: block; transform: rotate(.7deg); filter: grayscale(1) contrast(.85) }</style><img src="${page}">`);
    await paper.waitForTimeout(300);
    await paper.screenshot({ path: scan });
    const id = await upload(scan);
    await d.goto(`${B}/review/${id}`);
    await d.getByRole('button', { name: 'Compare' }).click();
    await shot(d, 'duplicate.png');
    await call('DELETE', `/api/docs/${id}`);
  }
  // ---------- phone: four screens side by side ----------
  if (!only) {
  const p = await context({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, permissions: ['camera'] }, state);
  await p.clock.setFixedTime(new Date('2026-10-26T10:00:00'));
  await p.addInitScript(() => localStorage.setItem('sb-autoshot', 'off'));
  const screens = [];
  const snap = async () => { await p.waitForTimeout(900); screens.push((await p.screenshot()).toString('base64')); };
  await p.goto(B + '/'); await p.getByText('Recently filed').waitFor(); await snap();
  await p.goto(B + '/scan');
  await p.waitForFunction(() => document.querySelector('video')?.videoWidth > 0);
  await p.waitForTimeout(1500);
  await p.getByRole('button', { name: 'Take photo' }).click();
  await p.getByText('Adjust the corners').waitFor(); await snap();
  await p.goto(B + '/archive?q=strom'); await p.locator('a.doccard').first().waitFor(); await snap();
  await p.locator('a.doccard').first().click();
  await p.getByRole('button', { name: 'Edit', exact: true }).waitFor(); await p.waitForTimeout(800); await snap();
  const strip = await context({ viewport: { width: 1632, height: 844 }, deviceScaleFactor: 1.5 });
  await strip.setContent(`<body style="margin:0;display:flex;gap:24px">${screens.map((s) => `<img width="390" height="844" src="data:image/png;base64,${s}">`).join('')}</body>`);
  await shot(strip, 'phone.png', { omitBackground: true });
  }
} finally {
  await browser?.close();
  server?.kill();
  await sleep(500);
  fs.rmSync(tmp, { recursive: true, force: true });
}
