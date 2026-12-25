<script>
  // The Halloween edition: cobwebs slowly grow in the corners of the cards
  // while the page stays open, and the pointer sweeps them away; a spider
  // lets itself down from a card and climbs back when the pointer comes
  // close; now and then a few bats flutter past and dodge the pointer.
  // One canvas above everything, which takes no clicks; it rests while the
  // tab is hidden.
  import { onMount } from 'svelte';

  const SURFACES = '.card, .snowcap';
  // a web is finished after about four minutes
  const GROW = (Number(localStorage.getItem('sb-spook-rate')) || 1) / 240;
  const SPOKES = 5, RINGS = 5;

  let canvas = $state();

  onMount(() => {
    const ctx = canvas.getContext('2d');
    const dpr = Math.min(devicePixelRatio || 1, 2);
    const between = (a, b) => a + Math.random() * (b - a);
    let w = 0, h = 0, t = 0, raf = 0, last = performance.now();
    const webs = new WeakMap(); // element → { inset, corners: [web, web] }
    let surfaces = []; // { corners, box }
    let mouse = null, floor = 0; // floor: the top of the phone's tab bar, or the bottom
    let threads = []; // torn threads, floating down
    let bats = [], nextBats = 2;
    let spider = null, nextSpider = 4;

    function resize() {
      w = innerWidth; h = innerHeight;
      canvas.width = w * dpr; canvas.height = h * dpr;
      canvas.style.width = w + 'px'; canvas.style.height = h + 'px';
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      measure();
    }
    // dx, dy: which way the web opens from its corner; late: starts later
    function web(dx, dy, late) {
      return { dx, dy, grown: -late, spokes: Array.from({ length: SPOKES }, () => between(0.78, 1)), pace: between(0.7, 1.3) };
    }
    function measure() {
      const out = [];
      for (const el of document.querySelectorAll(SURFACES)) {
        const r = el.getBoundingClientRect();
        if (r.width < 120 || r.height < 40 || r.bottom < 0 || r.top > h || el.closest('[role="dialog"]')) continue;
        let own = webs.get(el);
        if (!own) {
          // the web hangs inside the rounded corner
          own = { inset: Math.min(24, parseFloat(getComputedStyle(el).borderTopLeftRadius) || 0) * 0.29, corners: [web(-1, 1, between(0, 0.1)), web(-1, -1, between(0.15, 0.5))] };
          webs.set(el, own);
        }
        out.push({ el, own, box: r });
        if (out.length >= 40) break;
      }
      surfaces = out;
      floor = document.querySelector('.tabbar')?.getBoundingClientRect().top || h;
    }
    function place(s, c) {
      const { box: r, own } = s;
      return {
        x: c.dx > 0 ? r.left + own.inset : r.right - own.inset,
        y: c.dy > 0 ? r.top + own.inset : r.bottom - own.inset,
        // the lower one is small, and only where there is room for two
        size: c.dy > 0 ? Math.min(58, r.height * 0.7, r.width / 3) : r.height < 100 ? 0 : 34,
      };
    }

    function drawWeb(c, p) {
      const g = Math.min(1, c.grown);
      if (g <= 0 || !p.size) return;
      // first the spokes stretch out, then the rings are spun from the inside
      const reach = Math.min(1, g / 0.35);
      const tip = (i, part) => {
        const a = (i / (SPOKES - 1)) * Math.PI / 2, l = p.size * c.spokes[i] * part;
        return [p.x + c.dx * Math.cos(a) * l, p.y + c.dy * Math.sin(a) * l];
      };
      ctx.beginPath();
      for (let i = 0; i < SPOKES; i++) { ctx.moveTo(p.x, p.y); ctx.lineTo(...tip(i, reach)); }
      const spun = Math.max(0, (g - 0.3) / 0.7) * RINGS * (SPOKES - 1);
      for (let n = 0; n < spun; n++) {
        const part = (Math.floor(n / (SPOKES - 1)) + 1) / (RINGS + 0.4), i = n % (SPOKES - 1);
        const a = tip(i, part), b = tip(i + 1, part);
        // each thread sags towards the corner
        const mx = (a[0] + b[0]) / 2, my = (a[1] + b[1]) / 2;
        ctx.moveTo(...a);
        ctx.quadraticCurveTo(mx + (p.x - mx) * 0.2, my + (p.y - my) * 0.2, ...b);
      }
      ctx.stroke();
    }
    // the pointer sweeps webs away
    function sweep(x, y, far) {
      for (const s of surfaces) for (const c of s.own.corners) {
        if (c.grown <= 0.05) continue;
        const p = place(s, c);
        if ((x - p.x) * c.dx < -8 || (y - p.y) * c.dy < -8 || Math.hypot(x - p.x, y - p.y) > p.size) continue;
        c.grown -= Math.min(0.3, far / 90);
        if (threads.length < 60) threads.push({ x, y, len: between(6, 16), a: between(0, 3), spin: between(-1.5, 1.5), vy: between(14, 32), life: 1 });
        if (c.grown <= 0.05) c.grown = -between(0.05, 0.2);
      }
    }

    function flock() {
      const right = Math.random() < 0.5, y = between(0.08, 0.5) * h;
      const n = Math.round(between(2, w < 700 ? 3 : 6));
      for (let i = 0; i < n; i++) {
        const v = between(110, 170);
        bats.push({ x: right ? -30 - i * between(25, 60) : w + 30 + i * between(25, 60), y: y + between(-60, 60), vx: right ? v : -v, vy: 0, size: between(8, 15), phase: between(0, 6), dir: right ? 1 : -1, speed: v });
      }
    }
    function drawBat(b) {
      const s = b.size, flap = Math.sin(t * 16 + b.phase); // wing tips up and down
      ctx.save();
      ctx.translate(b.x, b.y);
      ctx.rotate(Math.max(-0.4, Math.min(0.4, b.vy / 300)) * b.dir);
      ctx.beginPath();
      for (const m of [1, -1]) {
        const tipY = -flap * s * 0.75;
        ctx.moveTo(0, -s * 0.25);
        ctx.quadraticCurveTo(m * s * 0.7, -s * 0.55 + tipY * 0.5, m * s * 1.6, tipY);
        ctx.quadraticCurveTo(m * s * 1.15, tipY * 0.5 + s * 0.05, m * s * 1.0, tipY * 0.4 + s * 0.42);
        ctx.quadraticCurveTo(m * s * 0.7, tipY * 0.2 + s * 0.1, m * s * 0.45, s * 0.42);
        ctx.quadraticCurveTo(m * s * 0.2, s * 0.2, 0, s * 0.5);
      }
      ctx.fill();
      ctx.beginPath();
      ctx.ellipse(0, 0, s * 0.24, s * 0.45, 0, 0, 6.283);
      ctx.fill();
      ctx.beginPath(); // ears
      ctx.moveTo(-s * 0.24, -s * 0.2); ctx.lineTo(-s * 0.2, -s * 0.68); ctx.lineTo(0, -s * 0.4);
      ctx.lineTo(s * 0.2, -s * 0.68); ctx.lineTo(s * 0.24, -s * 0.2);
      ctx.fill();
      ctx.restore();
    }

    function hangSpider() {
      const fit = surfaces.filter((s) => s.box.bottom > 0 && s.box.bottom + 70 < floor);
      if (!fit.length) return;
      const s = fit[Math.floor(Math.random() * fit.length)];
      spider = { el: s.el, at: between(0.12, 0.88), len: 0, goal: between(40, Math.min(120, floor - s.box.bottom - 20)), stay: between(9, 18), up: false };
    }
    function moveSpider(dt) {
      const r = spider.el.isConnected && spider.el.getBoundingClientRect();
      if (!r || r.bottom < 0 || r.bottom > h) { spider = null; nextSpider = 5; return null; }
      const x0 = r.left + r.width * spider.at, sway = Math.sin(t * 1.1) * spider.len * 0.05;
      const x = x0 + sway, y = r.bottom + spider.len;
      if (mouse && Math.hypot(mouse.x - x, mouse.y - y) < 70) spider.up = true;
      if (spider.up) {
        spider.len -= 170 * dt;
        if (spider.len <= 0) { spider = null; nextSpider = between(12, 30); return null; }
      } else {
        spider.len += (spider.goal + Math.sin(t * 0.8) * 5 - spider.len) * dt * 1.2;
        spider.stay -= dt;
        if (spider.stay < 0) spider.up = true;
      }
      return { x0, y0: r.bottom, x, y };
    }
    function drawSpider(p, ink, silk) {
      ctx.strokeStyle = silk; ctx.lineWidth = 0.8;
      ctx.beginPath(); ctx.moveTo(p.x0, p.y0); ctx.lineTo(p.x, p.y); ctx.stroke();
      ctx.strokeStyle = ink; ctx.fillStyle = ink; ctx.lineWidth = 1.2;
      ctx.beginPath();
      const pull = Math.sin(t * (spider.up ? 22 : 2)) * 1.2;
      for (const m of [1, -1]) for (let i = 0; i < 4; i++) {
        const lift = (i - 1.5) * 4;
        ctx.moveTo(p.x + m * 2, p.y + 4 + lift * 0.3);
        ctx.quadraticCurveTo(p.x + m * 8, p.y + lift - 3 + pull * (i % 2 ? 1 : -1), p.x + m * 10, p.y + 5 + lift * 1.3);
      }
      ctx.stroke();
      ctx.beginPath(); ctx.arc(p.x, p.y + 8, 5, 0, 6.283); ctx.arc(p.x, p.y + 2, 3, 0, 6.283); ctx.fill();
      ctx.fillStyle = '#ff9a3c';
      ctx.beginPath(); ctx.arc(p.x - 1.2, p.y + 1.6, 0.8, 0, 6.283); ctx.arc(p.x + 1.2, p.y + 1.6, 0.8, 0, 6.283); ctx.fill();
    }

    function frame(now) {
      const dt = Math.min(0.05, (now - last) / 1000);
      last = now; t += dt;
      ctx.clearRect(0, 0, w, h);
      const set = document.documentElement.dataset.theme;
      const dark = set ? set === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
      const silk = dark ? 'rgba(235,228,245,0.42)' : 'rgba(70,58,82,0.36)';
      const ink = dark ? '#8d78ad' : '#33263f';

      // webs and spider stay behind the tab bar
      ctx.save();
      ctx.beginPath(); ctx.rect(0, 0, w, floor); ctx.clip();
      ctx.strokeStyle = silk; ctx.lineWidth = 0.8;
      for (const s of surfaces) for (const c of s.own.corners) {
        c.grown = Math.min(1, c.grown + GROW * c.pace * dt);
        drawWeb(c, place(s, c));
      }
      threads = threads.filter((f) => (f.life -= dt * 0.7) > 0);
      for (const f of threads) {
        f.y += f.vy * dt; f.x += Math.sin(t * 2 + f.a) * 10 * dt; f.a += f.spin * dt;
        ctx.globalAlpha = f.life;
        ctx.beginPath();
        ctx.moveTo(f.x, f.y);
        ctx.quadraticCurveTo(f.x + Math.cos(f.a + 0.7) * f.len * 0.6, f.y + Math.sin(f.a + 0.7) * f.len * 0.6, f.x + Math.cos(f.a) * f.len, f.y + Math.sin(f.a) * f.len);
        ctx.stroke();
      }
      ctx.globalAlpha = 1;

      if (spider) { const p = moveSpider(dt); if (p) drawSpider(p, ink, silk); }
      else if ((nextSpider -= dt) < 0) { nextSpider = 5; hangSpider(); }
      ctx.restore();

      if (!bats.length && (nextBats -= dt) < 0) { nextBats = between(14, 30); flock(); }
      ctx.fillStyle = ink;
      ctx.globalAlpha = 0.85;
      for (const b of bats) {
        b.vy += Math.sin(t * 2.3 + b.phase) * 160 * dt;
        if (mouse) {
          const dx = b.x - mouse.x, dy = b.y - mouse.y, d = Math.hypot(dx, dy);
          if (d < 130 && d > 0) { b.vx += (dx / d) * 700 * dt; b.vy += (dy / d) * 1100 * dt; }
        }
        b.vx += (b.dir * b.speed - b.vx) * dt; b.vy *= 1 - dt;
        b.x += b.vx * dt; b.y += b.vy * dt;
        drawBat(b);
      }
      ctx.globalAlpha = 1;
      bats = bats.filter((b) => (b.dir > 0 ? b.x < w + 40 : b.x > -40) && b.y > -200 && b.y < h + 200);
      raf = requestAnimationFrame(frame);
    }

    const onMove = (e) => {
      if (mouse) sweep(e.clientX, e.clientY, Math.hypot(e.clientX - mouse.x, e.clientY - mouse.y));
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

<canvas class="spooks" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  .spooks { position: fixed; inset: 0; z-index: 30; pointer-events: none; }
</style>
