// The seasonal editions. Halloween (15 October to 1 November): bats, cobwebs,
// a spider and pumpkin colours. Winter (1 December to 6 January): falling
// snow that settles on the cards. Both bring a greeting and the companion in
// a fitting hat. Each is on by itself in its season ("auto"), always on, or
// off. Kept in this browser.
import { writable, derived } from 'svelte/store';

const KEY = 'sb-season';
// mode and snow belong to winter; they were there first
const defaults = { mode: 'auto', snow: true, halloween: 'auto', spooks: true, companion: true };

function read() {
  try { return { ...defaults, ...JSON.parse(localStorage.getItem(KEY) || '{}') }; } catch { return { ...defaults }; }
}
export const season = writable(read());
season.subscribe((v) => { try { localStorage.setItem(KEY, JSON.stringify(v)); } catch {} });

/** Is it winter by the calendar: 1 December to 6 January. */
export function wintertime(d = new Date()) {
  const m = d.getMonth(), day = d.getDate();
  return m === 11 || (m === 0 && day <= 6);
}
/** Is it Halloween season by the calendar: 15 October to 1 November. */
export function halloweentime(d = new Date()) {
  const m = d.getMonth(), day = d.getDate();
  return (m === 9 && day >= 15) || (m === 10 && day === 1);
}

/** The edition to show: "winter", "halloween" or "". Always on beats the calendar. */
export function editionFor(s, d = new Date()) {
  if (s.halloween === 'on') return 'halloween';
  if (s.mode === 'on') return 'winter';
  if (s.halloween === 'auto' && halloweentime(d)) return 'halloween';
  if (s.mode === 'auto' && wintertime(d)) return 'winter';
  return '';
}
/** Sets one edition's mode; only one can be always on, the other goes back to its season. */
export function setMode(s, which, mode) {
  const next = { ...s, [which]: mode };
  const other = which === 'mode' ? 'halloween' : 'mode';
  if (mode === 'on' && next[other] === 'on') next[other] = 'auto';
  return next;
}

/** What the start page and the companion say. */
export function greeting(edition, d = new Date()) {
  const m = d.getMonth(), day = d.getDate();
  if (edition === 'halloween') return m === 9 && day >= 25 ? 'Happy Halloween' : 'Boo';
  return (m === 11 && day >= 20) || (m === 0 && day <= 1) ? 'Happy holidays' : 'Hello';
}

const reducedMotion = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

export const edition = derived(season, (s) => editionFor(s));
/** Snow and bats only where motion is welcome. */
export const snowing = derived(season, (s) => s.snow && !reducedMotion && editionFor(s) === 'winter');
export const spooking = derived(season, (s) => s.spooks && !reducedMotion && editionFor(s) === 'halloween');
export const companionOn = derived(season, (s) => s.companion && editionFor(s) !== '');
