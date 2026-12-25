// The seasonal editions: each has its days in the year, something that
// happens on the page, a greeting, and a hat for the companion. Each is on
// by itself in its season ("auto"), always on, or off. Kept in this browser.
import { writable, readable, derived } from 'svelte/store';

const md = (d) => (d.getMonth() + 1) * 100 + d.getDate(); // 24 December = 1224

/** Easter Sunday (Gregorian calendar, Gauss/Meeus). */
export function easterSunday(y) {
  const a = y % 19, b = Math.floor(y / 100), c = y % 100;
  const h = (19 * a + b - Math.floor(b / 4) - Math.floor((b - Math.floor((b + 8) / 25) + 1) / 3) + 15) % 30;
  const l = (32 + 2 * (b % 4) + 2 * Math.floor(c / 4) - h - (c % 4)) % 7;
  const m = Math.floor((a + 11 * h + 22 * l) / 451), n = h + l - 7 * m + 114;
  return new Date(y, Math.floor(n / 31) - 1, (n % 31) + 1);
}
// days from Easter Sunday; Date.UTC keeps the change to summer time out of it
function fromEaster(d) {
  const e = easterSunday(d.getFullYear());
  return Math.round((Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) - Date.UTC(e.getFullYear(), e.getMonth(), e.getDate())) / 864e5);
}

/** The editions. key and effect are the names of their settings; the first one in season wins. */
export const editions = [
  { id: 'newyear', key: 'newyear', name: 'New Year', when: '31 December and 1 January', effect: 'fireworks', effectName: 'Fireworks',
    about: 'Fireworks, and one more wherever you click on an empty spot. The snow of the winter edition stays.',
    season: (d) => md(d) === 1231 || md(d) === 101 },
  { id: 'easter', key: 'easter', name: 'Easter', when: 'Palm Sunday to Easter Monday', effect: 'eggs', effectName: 'Bunny and eggs',
    about: 'A bunny hops along the cards and leaves eggs. Touch one with the pointer and it hatches.',
    season: (d) => fromEaster(d) >= -7 && fromEaster(d) <= 1 },
  { id: 'summer', key: 'summer', name: 'Start of summer', when: '20 June to 4 July', effect: 'meadow', effectName: 'Meadow and butterflies',
    about: 'A meadow slowly grows on the cards while the page stays open and bends to the pointer, with butterflies, or fireflies in the dark theme.',
    season: (d) => md(d) >= 620 && md(d) <= 704 },
  { id: 'halloween', key: 'halloween', name: 'Halloween', when: '15 October to 1 November', effect: 'spooks', effectName: 'Bats, cobwebs and a spider',
    about: 'Cobwebs grow in the corners of the cards until the pointer sweeps them away, with a shy spider and a few bats.',
    season: (d) => md(d) >= 1015 && md(d) <= 1101 },
  // winter was the first edition: its setting is just called "mode"
  { id: 'winter', key: 'mode', name: 'Winter', when: '1 December to 6 January', effect: 'snow', effectName: 'Snow',
    about: 'Snow settles on the cards while the page stays open. Push the pointer along a snowy edge from left to right and it rolls into a snowball.',
    season: (d) => md(d) >= 1201 || md(d) <= 106 },
];

const KEY = 'sb-season';
export const defaults = { companion: true, ...Object.fromEntries(editions.flatMap((e) => [[e.key, 'auto'], [e.effect, true]])) };

function read() {
  try { return { ...defaults, ...JSON.parse(localStorage.getItem(KEY) || '{}') }; } catch { return { ...defaults }; }
}
export const season = writable(read());
season.subscribe((v) => { try { localStorage.setItem(KEY, JSON.stringify(v)); } catch {} });

const shows = (e, s, d) => s[e.key] === 'on' || (s[e.key] === 'auto' && e.season(d));

/** The id of the edition to show, or "". Always on beats the calendar. */
export function editionFor(s, d = new Date()) {
  return (editions.find((e) => s[e.key] === 'on') || editions.find((e) => shows(e, s, d)))?.id || '';
}
/** What happens on the page: "snow", "fireworks" … Snow goes on over New Year. */
export function effectsFor(s, d = new Date()) {
  const id = editionFor(s, d);
  return editions.filter((e) => s[e.effect] && (e.id === id || (id === 'newyear' && e.id === 'winter' && shows(e, s, d)))).map((e) => e.effect);
}
/** Sets one edition's mode; only one can be always on, another goes back to its season. */
export function setMode(s, key, mode) {
  const next = { ...s, [key]: mode };
  if (mode === 'on') for (const e of editions) if (e.key !== key && next[e.key] === 'on') next[e.key] = 'auto';
  return next;
}

/** What the start page and the companion say. */
export function greeting(id, d = new Date()) {
  const day = md(d);
  switch (id) {
    case 'newyear': return day === 1231 ? 'Happy New Year’s Eve' : 'Happy New Year';
    case 'easter': return fromEaster(d) >= -2 && fromEaster(d) <= 1 ? 'Happy Easter' : 'Hello';
    case 'summer': return 'Happy summer';
    case 'halloween': return day >= 1025 && day <= 1031 ? 'Happy Halloween' : 'Boo';
    default: return day >= 1220 || day <= 101 ? 'Happy holidays' : 'Hello';
  }
}

const reducedMotion = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

/** The time, by the minute: an app left open changes with the calendar. */
export const now = readable(new Date(), (set) => {
  const id = setInterval(() => set(new Date()), 60000);
  return () => clearInterval(id);
});
export const edition = derived([season, now], ([s, d]) => editionFor(s, d));
/** Only where motion is welcome. A string, so that it changes only when it differs. */
export const effects = derived([season, now], ([s, d]) => (reducedMotion ? '' : effectsFor(s, d).join(' ')));
export const companionOn = derived([season, edition], ([s, id]) => s.companion && id !== '');
