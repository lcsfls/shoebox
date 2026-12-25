// The canvas behind a seasonal effect: sized to the window, drawn every
// frame, resting while the tab is hidden, and knowing where the cards and
// the pointer are.
const SURFACES = '.card, .snowcap';

/**
 * draw(s, dt) paints a frame, make(width) sets up what belongs to one card,
 * moved(s, from) and pressed(s, event) follow the pointer.
 * s: { ctx, w, h, t, dark, mouse, floor, cards: [{ el, left, right, top, bottom, width, own, ground }] };
 * ground(x) is the height of the card's upper edge at x from its left end, rounded corners included.
 * Returns the function that takes it all down.
 */
export function stage(canvas, { draw, make = () => ({}), moved, pressed }) {
  const ctx = canvas.getContext('2d');
  const dpr = Math.min(devicePixelRatio || 1, 2);
  const owned = new WeakMap();
  const s = { ctx, w: 0, h: 0, t: 0, dark: false, mouse: null, floor: 0, cards: [] };
  let raf = 0, last = performance.now();

  function measure() {
    const out = [];
    for (const el of document.querySelectorAll(SURFACES)) {
      const r = el.getBoundingClientRect();
      if (r.width < 120 || r.height < 40 || r.bottom < 0 || r.top > s.h || el.closest('[role="dialog"]')) continue;
      if (!owned.has(el)) owned.set(el, { ...make(r.width), corner: cornerOf(el) });
      const own = owned.get(el);
      out.push({ el, left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, own, ground: (x) => r.top + drop(x, r.width, own.corner) });
      if (out.length >= 40) break;
    }
    s.cards = out;
    s.floor = document.querySelector('.tabbar')?.getBoundingClientRect().top || s.h; // the phone's tab bar
    const set = document.documentElement.dataset.theme;
    s.dark = set ? set === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
  }
  function resize() {
    s.w = innerWidth; s.h = innerHeight;
    canvas.width = s.w * dpr; canvas.height = s.h * dpr;
    canvas.style.width = s.w + 'px'; canvas.style.height = s.h + 'px';
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    measure();
  }
  function frame(now) {
    const dt = Math.min(0.05, (now - last) / 1000);
    last = now; s.t += dt;
    ctx.clearRect(0, 0, s.w, s.h);
    ctx.save();
    ctx.beginPath(); ctx.rect(0, 0, s.w, s.floor); ctx.clip();
    draw(s, dt);
    ctx.restore();
    raf = requestAnimationFrame(frame);
  }
  const onMove = (e) => {
    const from = s.mouse;
    s.mouse = { x: e.clientX, y: e.clientY };
    if (from) moved?.(s, from);
  };
  const onDown = (e) => pressed?.(s, e);
  const onEnd = (e) => { if (e.type !== 'pointerup' || e.pointerType === 'touch') s.mouse = null; };
  const onVis = () => {
    cancelAnimationFrame(raf);
    if (!document.hidden) { last = performance.now(); raf = requestAnimationFrame(frame); }
  };
  const page = document.documentElement;
  const listen = [
    [window, 'resize', resize], [window, 'scroll', measure, { passive: true, capture: true }],
    [window, 'pointermove', onMove, { passive: true }], [window, 'pointerdown', onDown, { passive: true }],
    [window, 'pointerup', onEnd], [window, 'pointercancel', onEnd], [page, 'pointerleave', onEnd],
    [document, 'visibilitychange', onVis],
  ];
  for (const [on, ...l] of listen) on.addEventListener(...l);
  resize();
  const measuring = setInterval(measure, 400);
  raf = requestAnimationFrame(frame);
  return () => {
    cancelAnimationFrame(raf);
    clearInterval(measuring);
    for (const [on, ...l] of listen) on.removeEventListener(...l);
  };
}

/** The radius of an element's upper corners. */
export const cornerOf = (el) => parseFloat(getComputedStyle(el).borderTopLeftRadius) || 0;
/** How far the edge of a card has dropped at x (from its left end), by its rounded corners. */
export function drop(x, width, r) {
  const in_ = r - Math.min(x, width - x); // how far into the corner
  return in_ <= 0 ? 0 : r - Math.sqrt(Math.max(0, r * r - Math.min(in_, r) ** 2));
}

export const between = (a, b) => a + Math.random() * (b - a);
export const pick = (list) => list[Math.floor(Math.random() * list.length)];
/** Seasons run faster for tests and screenshots: localStorage sb-season-rate. */
export const rate = () => Number(localStorage.getItem('sb-season-rate')) || 1;
