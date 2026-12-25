// The winter edition: falling snow that settles on the cards, a companion
// in a woolly hat, a holiday greeting. On by itself from 1 December to
// 6 January ("auto"), or always on, or off; snow and companion each can be
// switched off. Kept in this browser.
import { writable, derived } from 'svelte/store';

const KEY = 'sb-season';
const defaults = { mode: 'auto', snow: true, companion: true };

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
/** Christmas to New Year's Day, for the greeting. */
export function holidays(d = new Date()) {
  const m = d.getMonth(), day = d.getDate();
  return (m === 11 && day >= 20) || (m === 0 && day <= 1);
}

const reducedMotion = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

export const winter = derived(season, (s) => s.mode === 'on' || (s.mode === 'auto' && wintertime()));
/** Snow falls only where motion is welcome. */
export const snowing = derived(season, (s) => s.snow && !reducedMotion && (s.mode === 'on' || (s.mode === 'auto' && wintertime())));
export const companionOn = derived(season, (s) => s.companion && (s.mode === 'on' || (s.mode === 'auto' && wintertime())));
