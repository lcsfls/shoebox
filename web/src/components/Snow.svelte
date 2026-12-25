<script>
  // Snow for the winter edition: it falls over the page and slowly settles
  // on the top edges of the cards while the page stays open. Moving the
  // pointer along a snowy edge from left to right rolls the snow up into a
  // snowball, which stays where it was left. One canvas above everything,
  // which takes no clicks. While the tab is hidden it rests, and catches up on
  // that time's snow when the tab is back.
  import { onMount } from 'svelte';
  import { cornerOf, drop } from '../lib/stage.js';

  const COL = 3; // width of one column of settled snow, px
  const MAX = 18; // the deepest snow on an edge, px
  const AWAY = 300; // at most this many seconds are caught up on
  // data-snow: an edge in the menu, with the depth it has room for
  const SURFACES = ".card, .snowcap, .todo > li:first-child, .side [data-snow], .side [aria-current='page'] > .hl";
  // snow one flake leaves behind: a visible layer after half a minute,
  // a thick one after a few
  const FALL = Number(localStorage.getItem('sb-snow-rate')) || 4;

  let canvas = $state();

  onMount(() => {
    const ctx = canvas.getContext('2d');
    const dpr = Math.min(devicePixelRatio || 1, 2);
    let w = 0, h = 0;
    let flakes = [];
    const caps = new WeakMap(); // element → { cols, ground, holds, corner, slip, balls: [{ x, v, mass, turn }] }
    let surfaces = []; // { el, top, left, right }
    let wind = 0, windGoal = 0, t = 0, raf = 0, last = performance.now();
    let mouse = null;
    let clumps = []; // snow that slid off a corner, falling

    function resize() {
      w = innerWidth; h = innerHeight;
      canvas.width = w * dpr; canvas.height = h * dpr;
      canvas.style.width = w + 'px'; canvas.style.height = h + 'px';
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      const n = Math.round(Math.min(w < 700 ? 60 : 140, (w * h) / 9000));
      while (flakes.length < n) flakes.push(flake(true));
      flakes.length = n;
      measure();
    }
    function flake(anywhere) {
      const r = 0.8 + Math.random() * 2.2;
      return { x: Math.random() * w, y: anywhere ? Math.random() * h : -10, r, vy: 18 + r * 14 + Math.random() * 10, phase: Math.random() * 6.3, a: 0.45 + Math.random() * 0.5 };
    }
    // the top edges snow can lie on: cards in view, wide enough
    function measure() {
      const out = [];
      const open = document.querySelector('.side .libswitch .menu')?.getBoundingClientRect(); // lies over the menu's edges
      for (const el of document.querySelectorAll(SURFACES)) {
        const mark = el.classList.contains('hl'); // the text marker reaches a little past its words
        let r = el.getBoundingClientRect();
        if (mark) r = new DOMRect(r.x - 6, r.y - 1, r.width + 12, r.height);
        if (open && r.top > open.top - 5 && r.top < open.bottom + 20) continue;
        if (r.width < 40 || r.bottom < 0 || r.top > h || r.top < 0 || el.closest('[role="dialog"]')) continue;
        let cap = caps.get(el);
        const n = Math.ceil(r.width / COL);
        if (!cap || cap.cols.length !== n) {
          // the ground falls away at the rounded corners, and the steeper it is, the less snow it holds
          const corner = Math.min(cornerOf(el), r.width / 2, r.height / 2);
          const max = Number(el.dataset.snow) || (mark ? 6 : MAX);
          const ground = Float32Array.from({ length: n }, (_, i) => drop(Math.min(r.width, (i + 0.5) * COL), r.width, corner));
          const holds = ground.map((g, i) => {
            const steep = Math.abs((ground[i + 1] ?? corner) - (ground[i - 1] ?? corner)) / (2 * COL);
            const end = corner < 4 ? Math.min(1, (Math.min(i, n - 1 - i) + 0.5) * COL / 16) : 1; // a bare end can't hold a wall of snow
            return max * Math.sin(end * Math.PI / 2) * Math.max(0, 1 - steep / 1.3) ** 0.8;
          });
          cap = { cols: new Float32Array(n), balls: [], ground, holds, max, corner, slip: [0, 0] };
          caps.set(el, cap);
        }
        out.push({ el, cap, top: r.top, left: r.left, right: r.right });
        if (out.length >= 60) break;
      }
      surfaces = out;
    }
    const groundAt = (s, x) => s.cap.ground[Math.max(0, Math.min(s.cap.ground.length - 1, Math.floor(x / COL)))];
    function land(s, x) {
      const c = Math.floor((x - s.left) / COL);
      for (let k = -3; k <= 3; k++) {
        const i = c + k;
        if (i >= 0 && i < s.cap.cols.length) s.cap.cols[i] += FALL * (1 - Math.abs(k) / 4);
      }
    }
    // snow slides down into soft mounds; at the corners it slips over the edge
    function settle(s) {
      const c = s.cap.cols, n = c.length;
      let prev = c[0];
      for (let i = 1; i < n - 1; i++) {
        const cur = c[i];
        c[i] = cur * 0.5 + (prev + c[i + 1]) * 0.25;
        prev = cur;
      }
      // what the slope can't hold moves on towards the edge, from the middle outwards
      const { holds, max, slip, corner } = s.cap, half = n >> 1;
      for (const [side, step] of [[0, -1], [1, 1]]) {
        for (let i = side ? half : half - 1; i >= 0 && i < n; i += step) {
          let over = c[i] - holds[i];
          if (holds[i] < max) over = Math.max(over, c[i] * 0.004); // and a little creeps down anyway
          else if (over > 0) { c[i] = max; continue; }
          if (over <= 0) continue;
          c[i] -= over;
          const to = i + step;
          if (to >= 0 && to < n && holds[to] > 0) c[to] += over; else slip[side] += over;
        }
        if (slip[side] < 5) continue;
        // enough has gathered: it comes off in one piece
        const r = Math.min(4, 1.2 + Math.sqrt(slip[side]) * 0.5), out = side ? 1 : -1;
        clumps.push({ x: (side ? s.right : s.left) + out * r * 0.4, y: s.top + corner * 0.6, vx: out * (6 + Math.random() * 8), vy: 10, r, life: 1.2 });
        slip[side] = 0;
      }
    }
    // Pushing along a snowy edge from left to right starts a snowball. From
    // then on the ball is held: it rolls after the pointer, which may stray
    // well above or below the edge. Let go, it rolls on a little and stays.
    const ballR = (b) => Math.min(24, 3 + Math.sqrt(b.mass) * 0.9);
    let held = null; // { cap, ball }
    function push(x, y, dx, dy) {
      if (held) {
        const s = surfaces.find((s) => s.cap === held.cap);
        if (s && y > s.top - 90 && y < s.top + 60 && x > s.left - 60 && x < s.right + 60) return;
        held = null;
      }
      if (Math.abs(dx) <= Math.abs(dy)) return; // only passing through
      for (const s of surfaces) {
        if (x < s.left || x > s.right || y < s.top - 45 || y > s.top + 12) continue;
        const at = x - s.left, balls = s.cap.balls;
        // a ball the pointer touched or swept across on its way here
        let ball = balls.find((b) => at + ballR(b) + 8 > b.x && at - dx - ballR(b) - 8 < b.x || Math.abs(b.x - at) < ballR(b) + 8);
        if (!ball && dx > 0 && balls.length < 6 && s.cap.cols[Math.min(s.cap.cols.length - 1, Math.floor(at / COL))] > 0.3) {
          ball = { x: at, v: 0, mass: 0, turn: 0 };
          balls.push(ball);
        }
        if (ball) { held = { cap: s.cap, ball }; return; }
      }
    }
    function rollBalls(s, dt) {
      const balls = s.cap.balls, width = s.right - s.left;
      for (const b of balls) {
        if (held?.ball === b) b.v += (Math.max(-1100, Math.min(1100, (mouse.x - s.left - b.x) * 11)) - b.v) * Math.min(1, dt * 14);
        else b.v = Math.abs(b.v) < 3 ? 0 : Math.max(-420, Math.min(420, b.v)) * Math.exp(-4 * dt);
        if (!b.v) continue;
        const r = ballR(b), from = b.x;
        const end = Math.max(r, s.cap.corner * 0.6); // it stops before the corner gets steep
        b.x = Math.max(end, Math.min(width - end, from + b.v * dt));
        if (b.x === end || b.x === width - end) b.v = 0;
        b.turn += (b.x - from) / r;
        // it takes up the snow it rolls over, and only that
        const c = s.cap.cols, lo = Math.max(0, Math.floor(Math.min(from, b.x) / COL)), hi = Math.min(c.length - 1, Math.floor(Math.max(from, b.x) / COL));
        for (let i = lo; i <= hi; i++) { b.mass += c[i]; c[i] = 0; }
      }
      // two that meet become one
      for (let i = balls.length - 1; i > 0; i--) for (let k = 0; k < i; k++) {
        const a = balls[k], b = balls[i];
        if (Math.abs(a.x - b.x) > (ballR(a) + ballR(b)) * 0.7) continue;
        const [keep, gone] = held?.ball === b || (held?.ball !== a && b.mass > a.mass) ? [b, a] : [a, b];
        keep.mass += gone.mass;
        balls.splice(balls.indexOf(gone), 1);
        break;
      }
    }

    function fall(dt) {
      t += dt;
      if (Math.random() < dt * 0.3) windGoal = (Math.random() - 0.5) * 30;
      wind += (windGoal - wind) * dt * 0.5;
      for (const f of flakes) {
        const py = f.y;
        f.y += f.vy * dt;
        f.x += (Math.sin(t * 1.3 + f.phase) * 12 + wind) * dt;
        for (const s of surfaces) {
          if (f.x < s.left || f.x > s.right) continue;
          const y = s.top + groundAt(s, f.x - s.left);
          if (py < y && f.y >= y) {
            if (Math.random() < 0.5) continue; // half of them fall on, to what lies below
            land(s, f.x);
            Object.assign(f, flake(false));
            break;
          }
        }
        if (f.y > h + 10 || f.x < -20 || f.x > w + 20) Object.assign(f, flake(false), { x: Math.random() * w });
      }
    }
    // nothing is drawn in a hidden tab: let the snow of that time fall at once
    function catchUp(seconds) {
      measure();
      for (let left = Math.min(AWAY, seconds); left > 0; left -= 0.1) {
        fall(0.1);
        for (const s of surfaces) settle(s);
      }
      clumps = [];
    }

    function frame(now) {
      const away = Math.max(0, (now - last) / 1000), dt = Math.min(0.05, away);
      last = now;
      if (away > 1) catchUp(away);
      fall(dt);
      ctx.clearRect(0, 0, w, h);
      const set = document.documentElement.dataset.theme;
      const dark = set ? set === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
      // falling: white on dark, a cold blue-grey on light, where white would vanish
      ctx.fillStyle = dark ? '#fff' : '#b7c7d8';
      for (const f of flakes) {
        ctx.globalAlpha = f.a;
        ctx.beginPath();
        ctx.arc(f.x, f.y, f.r, 0, 6.283);
        ctx.fill();
      }
      ctx.globalAlpha = 1;
      // settled snow and snowballs
      ctx.shadowColor = dark ? 'rgba(0,0,0,0.35)' : 'rgba(90,110,140,0.35)';
      ctx.shadowBlur = 3;
      ctx.shadowOffsetY = 1;
      for (const s of surfaces) {
        const c = s.cap.cols;
        if (Math.random() < 0.35) settle(s);
        ctx.beginPath();
        ctx.moveTo(s.left, s.top + s.cap.corner);
        let any = false;
        for (let i = 0; i < c.length; i++) {
          if (c[i] > 0.15) any = true;
          ctx.lineTo(Math.min(s.right, s.left + i * COL + COL / 2), s.top + s.cap.ground[i] - c[i]);
        }
        // back along the card's own outline
        ctx.lineTo(s.right, s.top + s.cap.corner);
        ctx.arcTo(s.right, s.top, s.right - s.cap.corner, s.top, s.cap.corner);
        ctx.lineTo(s.left + s.cap.corner, s.top);
        ctx.arcTo(s.left, s.top, s.left, s.top + s.cap.corner, s.cap.corner);
        ctx.closePath();
        if (any) {
          ctx.fillStyle = dark ? '#eef3f8' : '#fbfdff';
          ctx.fill();
          if (!dark) { ctx.strokeStyle = 'rgba(140,165,190,0.55)'; ctx.lineWidth = 0.8; ctx.stroke(); }
        }
        rollBalls(s, dt);
        for (const b of s.cap.balls) {
          const r = ballR(b), x = s.left + b.x, y = s.top + groundAt(s, b.x) - r;
          const g = ctx.createRadialGradient(x - r * 0.35, y - r * 0.35, r * 0.2, x, y, r);
          g.addColorStop(0, '#fff');
          g.addColorStop(1, dark ? '#cfd9e3' : '#dfe6ee');
          ctx.fillStyle = g;
          ctx.beginPath();
          ctx.arc(x, y, r, 0, 6.283);
          ctx.fill();
          if (r < 7) continue;
          // a few dents that turn with it, so it is seen to roll
          ctx.save();
          ctx.shadowColor = 'transparent';
          ctx.fillStyle = 'rgba(130,155,185,0.28)';
          for (const [a, d, size] of [[0.4, 0.62, 0.13], [2.3, 0.5, 0.17], [4.1, 0.68, 0.11], [5.3, 0.3, 0.09]]) {
            ctx.beginPath();
            ctx.arc(x + Math.cos(a + b.turn) * d * r, y + Math.sin(a + b.turn) * d * r, size * r, 0, 6.283);
            ctx.fill();
          }
          ctx.restore();
        }
      }
      ctx.fillStyle = dark ? '#eef3f8' : '#fbfdff';
      clumps = clumps.filter((k) => (k.life -= dt * 0.9) > 0 && k.y < h + 10);
      for (const k of clumps) {
        k.vy += 260 * dt; k.x += k.vx * dt; k.y += k.vy * dt;
        ctx.globalAlpha = Math.min(1, k.life * 2);
        ctx.beginPath(); ctx.ellipse(k.x, k.y, k.r, k.r * 0.8, 0, 0, 6.283); ctx.fill();
      }
      ctx.globalAlpha = 1;
      ctx.shadowColor = 'transparent';
      raf = requestAnimationFrame(frame);
    }

    const onMove = (e) => {
      const from = mouse;
      mouse = { x: e.clientX, y: e.clientY };
      if (from) push(mouse.x, mouse.y, mouse.x - from.x, mouse.y - from.y);
    };
    // a finger lifted, or the pointer out of the window: let go
    const onEnd = (e) => { if (e.type !== 'pointerup' || e.pointerType === 'touch') { held = null; mouse = null; } };
    const onVis = () => {
      cancelAnimationFrame(raf);
      if (!document.hidden) raf = requestAnimationFrame(frame);
    };
    resize();
    const measuring = setInterval(measure, 400);
    addEventListener('resize', resize);
    addEventListener('scroll', measure, { passive: true, capture: true });
    addEventListener('pointermove', onMove, { passive: true });
    for (const n of ['pointerup', 'pointercancel']) addEventListener(n, onEnd);
    document.documentElement.addEventListener('pointerleave', onEnd);
    document.addEventListener('visibilitychange', onVis);
    raf = requestAnimationFrame(frame);
    return () => {
      cancelAnimationFrame(raf);
      clearInterval(measuring);
      removeEventListener('resize', resize);
      removeEventListener('scroll', measure, { capture: true });
      removeEventListener('pointermove', onMove);
      for (const n of ['pointerup', 'pointercancel']) removeEventListener(n, onEnd);
      document.documentElement.removeEventListener('pointerleave', onEnd);
      document.removeEventListener('visibilitychange', onVis);
    };
  });
</script>

<canvas class="snow" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  .snow { position: fixed; inset: 0; z-index: 30; pointer-events: none; }
</style>
