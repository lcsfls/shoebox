<script>
  // Snow for the winter edition: it falls over the page and slowly settles
  // on the top edges of the cards while the page stays open. Moving the
  // pointer along a snowy edge from left to right rolls the snow up into a
  // snowball, which stays where it was left. One canvas above everything,
  // which takes no clicks; it rests while the tab is hidden.
  import { onMount } from 'svelte';

  const COL = 3; // width of one column of settled snow, px
  const MAX = 11; // the deepest snow on an edge, px
  const SURFACES = '.card, .snowcap';
  // snow one flake leaves behind: a visible layer after a minute or two,
  // a thick one after ten
  const FALL = Number(localStorage.getItem('sb-snow-rate')) || 0.9;

  let canvas = $state();

  onMount(() => {
    const ctx = canvas.getContext('2d');
    const dpr = Math.min(devicePixelRatio || 1, 2);
    let w = 0, h = 0;
    let flakes = [];
    const caps = new WeakMap(); // element → { cols: Float32Array, ball: { x, mass } | null }
    let surfaces = []; // { el, top, left, right }
    let wind = 0, windGoal = 0, t = 0, raf = 0, last = performance.now();
    let mouse = null;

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
      for (const el of document.querySelectorAll(SURFACES)) {
        const r = el.getBoundingClientRect();
        if (r.width < 60 || r.bottom < 0 || r.top > h || r.top < 0 || el.closest('[role="dialog"]')) continue;
        let cap = caps.get(el);
        const n = Math.ceil(r.width / COL);
        if (!cap || cap.cols.length !== n) {
          cap = { cols: new Float32Array(n), ball: null };
          caps.set(el, cap);
        }
        out.push({ el, cap, top: r.top, left: r.left, right: r.right });
        if (out.length >= 60) break;
      }
      surfaces = out;
    }
    function land(s, x) {
      const c = Math.floor((x - s.left) / COL);
      for (let k = -3; k <= 3; k++) {
        const i = c + k;
        if (i >= 0 && i < s.cap.cols.length) s.cap.cols[i] = Math.min(MAX, s.cap.cols[i] + FALL * (1 - Math.abs(k) / 4));
      }
    }
    // snow slides down into soft mounds; thin at the corners
    function settle(s) {
      const c = s.cap.cols, n = c.length;
      let prev = c[0];
      for (let i = 1; i < n - 1; i++) {
        const cur = c[i];
        c[i] = cur * 0.5 + (prev + c[i + 1]) * 0.25;
        prev = cur;
      }
      const edge = Math.min(6, n >> 2);
      for (let i = 0; i < edge; i++) { const f = (i + 1) / (edge + 1); c[i] = Math.min(c[i], MAX * f); c[n - 1 - i] = Math.min(c[n - 1 - i], MAX * f); }
    }
    // pushing along a snowy edge from left to right rolls a snowball
    function roll(x, y, dx) {
      if (dx <= 0) return;
      for (const s of surfaces) {
        if (x < s.left || x > s.right || y < s.top - 30 || y > s.top + 8) continue;
        const from = Math.max(0, Math.floor((x - dx - s.left) / COL)), to = Math.min(s.cap.cols.length - 1, Math.floor((x - s.left) / COL));
        let got = 0;
        for (let i = from; i <= to; i++) { got += s.cap.cols[i]; s.cap.cols[i] = 0; }
        if (got > 0 || s.cap.ball) {
          const ball = s.cap.ball || { x, mass: 0 };
          ball.mass += got;
          ball.x = Math.max(ballR(ball), Math.min(x - s.left, s.right - s.left - ballR(ball)));
          s.cap.ball = ball;
        }
      }
    }
    const ballR = (b) => Math.min(20, 3 + Math.sqrt(b.mass) * 0.9);

    function frame(now) {
      const dt = Math.min(0.05, (now - last) / 1000);
      last = now; t += dt;
      if (Math.random() < 0.005) windGoal = (Math.random() - 0.5) * 30;
      wind += (windGoal - wind) * dt * 0.5;
      ctx.clearRect(0, 0, w, h);
      const set = document.documentElement.dataset.theme;
      const dark = set ? set === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
      // falling: white on dark, a cold blue-grey on light, where white would vanish
      ctx.fillStyle = dark ? '#fff' : '#b7c7d8';
      for (const f of flakes) {
        const py = f.y;
        f.y += f.vy * dt;
        f.x += (Math.sin(t * 1.3 + f.phase) * 12 + wind) * dt;
        for (const s of surfaces) {
          if (py < s.top && f.y >= s.top && f.x >= s.left && f.x <= s.right) {
            land(s, f.x);
            Object.assign(f, flake(false));
            break;
          }
        }
        if (f.y > h + 10 || f.x < -20 || f.x > w + 20) Object.assign(f, flake(false), { x: Math.random() * w });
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
        ctx.moveTo(s.left, s.top);
        let any = false;
        for (let i = 0; i < c.length; i++) {
          if (c[i] > 0.15) any = true;
          ctx.lineTo(s.left + i * COL + COL / 2, s.top - c[i]);
        }
        ctx.lineTo(s.right, s.top);
        ctx.closePath();
        if (any) {
          ctx.fillStyle = dark ? '#eef3f8' : '#fbfdff';
          ctx.fill();
          if (!dark) { ctx.strokeStyle = 'rgba(140,165,190,0.55)'; ctx.lineWidth = 0.8; ctx.stroke(); }
        }
        const b = s.cap.ball;
        if (b) {
          const r = ballR(b), x = s.left + b.x;
          const g = ctx.createRadialGradient(x - r * 0.35, s.top - r * 1.35, r * 0.2, x, s.top - r, r);
          g.addColorStop(0, '#fff');
          g.addColorStop(1, dark ? '#cfd9e3' : '#e3e8ee');
          ctx.fillStyle = g;
          ctx.beginPath();
          ctx.arc(x, s.top - r, r, 0, 6.283);
          ctx.fill();
        }
      }
      ctx.shadowColor = 'transparent';
      raf = requestAnimationFrame(frame);
    }

    const onMove = (e) => {
      if (mouse) roll(e.clientX, e.clientY, e.clientX - mouse.x);
      mouse = { x: e.clientX, y: e.clientY };
    };
    const onVis = () => {
      cancelAnimationFrame(raf);
      if (!document.hidden) { last = performance.now(); raf = requestAnimationFrame(frame); }
    };
    resize();
    const measuring = setInterval(measure, 400);
    addEventListener('resize', resize);
    addEventListener('scroll', measure, { passive: true, capture: true });
    addEventListener('pointermove', onMove, { passive: true });
    document.addEventListener('visibilitychange', onVis);
    raf = requestAnimationFrame(frame);
    return () => {
      cancelAnimationFrame(raf);
      clearInterval(measuring);
      removeEventListener('resize', resize);
      removeEventListener('scroll', measure, { capture: true });
      removeEventListener('pointermove', onMove);
      document.removeEventListener('visibilitychange', onVis);
    };
  });
</script>

<canvas class="snow" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  .snow { position: fixed; inset: 0; z-index: 30; pointer-events: none; }
</style>
