<script>
  // The start of summer: a meadow slowly grows on the top edges of the cards
  // while the page stays open. It sways, bends to the pointer, and the
  // dandelion clocks lose their seeds when brushed. Butterflies rest on the
  // flowers; in the dark theme fireflies are out instead.
  import { onMount } from 'svelte';
  import { stage, between, pick, rate } from '../lib/stage.js';

  let canvas = $state();
  const wings = [['#f08a24', '#5a2d0c'], ['#4a90d9', '#1d3f6b'], ['#f2c230', '#7a5a08'], ['#d9628f', '#6b1f3d']];

  onMount(() => {
    const GROW = rate() / 200; // full grown after about three minutes
    let seeds = [], butterflies = [], fireflies = [];

    function make(width) {
      const plants = [], n = Math.min(26, Math.round(width / 34));
      for (let i = 0; i < n; i++) {
        const kind = Math.random() < 0.5 ? 'grass' : pick(['daisy', 'poppy', 'daisy', 'clover', 'dandelion']);
        plants.push({ at: (i + between(0.2, 0.8)) / n, kind, tall: kind === 'grass' ? between(5, 11) : between(10, 18), grown: -between(0, 0.45), bend: 0, v: 0, phase: between(0, 6), blades: [between(-4, -2), between(-1, 1), between(2, 4)] });
      }
      return { plants };
    }
    const tip = (s, c, p) => {
      const l = p.tall * Math.max(0, Math.min(1, p.grown)), a = p.bend + Math.sin(s.t * 1.2 + p.phase + p.at * 9) * 0.09;
      const x0 = c.left + p.at * c.width, y0 = c.ground(p.at * c.width);
      return { x0, y0, x: x0 + Math.sin(a) * l, y: y0 - Math.cos(a) * l, a, l };
    };
    function drawPlant(s, p, q) {
      const { ctx } = s, green = s.dark ? '#7fae5a' : '#5b8c3a';
      ctx.strokeStyle = green; ctx.lineWidth = 1.2;
      ctx.beginPath();
      if (p.kind === 'grass') for (const b of p.blades) { ctx.moveTo(q.x0 + b * 0.6, q.y0); ctx.quadraticCurveTo(q.x0 + b * 0.6, q.y0 - q.l * 0.6, q.x0 + b * 1.4 + (q.x - q.x0), q.y0 - q.l * (1 - Math.abs(b) * 0.07)); }
      else { ctx.moveTo(q.x0, q.y0); ctx.quadraticCurveTo(q.x0, q.y0 - q.l * 0.6, q.x, q.y); }
      ctx.stroke();
      if (p.kind === 'grass') return;
      const open = Math.max(0, (Math.min(1, p.grown) - 0.55) / 0.45); // the blossom comes last
      if (!open) return;
      ctx.save(); ctx.translate(q.x, q.y); ctx.rotate(q.a); ctx.scale(open, open);
      const petals = (n, r, size, color) => { ctx.fillStyle = color; for (let i = 0; i < n; i++) { const a = (i / n) * 6.283; ctx.beginPath(); ctx.ellipse(Math.cos(a) * r, Math.sin(a) * r, size, size * 0.6, a, 0, 6.283); ctx.fill(); } };
      const dot = (r, color) => { ctx.fillStyle = color; ctx.beginPath(); ctx.arc(0, 0, r, 0, 6.283); ctx.fill(); };
      if (p.kind === 'daisy') { if (!s.dark) { ctx.shadowColor = 'rgba(70,90,110,0.55)'; ctx.shadowBlur = 2; } petals(8, 3.3, 2.1, '#fff'); ctx.shadowColor = 'transparent'; dot(1.9, '#f2b91f'); }
      else if (p.kind === 'poppy') { petals(4, 2.3, 3.2, '#e0432f'); dot(1.4, '#3a1a14'); }
      else if (p.kind === 'clover') { petals(7, 2, 1.7, '#b56bc0'); dot(1.7, '#d59add'); }
      else {
        ctx.strokeStyle = s.dark ? 'rgba(240,240,250,0.75)' : 'rgba(110,120,140,0.7)'; ctx.lineWidth = 0.6;
        ctx.beginPath(); for (let i = 0; i < 14; i++) { const a = (i / 14) * 6.283; ctx.moveTo(0, 0); ctx.lineTo(Math.cos(a) * 5, Math.sin(a) * 5); } ctx.stroke();
        dot(1.1, '#8a7a55');
      }
      ctx.restore();
    }
    function blow(p, q, dir) {
      for (let i = 0; i < 11 && seeds.length < 80; i++) seeds.push({ x: q.x + between(-4, 4), y: q.y + between(-4, 4), vx: dir * between(15, 60), vy: -between(12, 40), phase: between(0, 6), life: between(0.8, 1.2) });
      p.grown = 0.5; // it blooms again
    }

    function flowers(s) {
      const out = [];
      for (const c of s.cards) if (c.top > 30 && c.top < s.floor - 5) for (const p of c.own.plants) if (p.kind !== 'grass' && p.kind !== 'dandelion' && p.grown >= 1) out.push([c, p]);
      return out;
    }
    function goSomewhere(s, b) {
      const all = flowers(s).filter(([, p]) => !butterflies.some((o) => o.on?.p === p));
      b.sit = 0;
      if (all.length && Math.random() < 0.65) { const [c, p] = pick(all); b.on = { el: c.el, p }; } else { b.on = null; b.to = { x: between(0.05, 0.95) * s.w, y: between(0.08, 0.75) * s.floor }; }
    }
    function butterfly(s, b, dt) {
      const { ctx, mouse } = s;
      let to = b.to, rest = false;
      if (b.on) {
        const c = s.cards.find((c) => c.el === b.on.el);
        if (!c || b.on.p.grown < 1) { goSomewhere(s, b); to = b.to; } else { const q = tip(s, c, b.on.p); to = { x: q.x, y: q.y - 3 }; }
      }
      to = to || { x: s.w / 2, y: s.h / 3 };
      if (mouse && Math.hypot(mouse.x - b.x, mouse.y - b.y) < 65) {
        const a = Math.atan2(b.y - mouse.y, b.x - mouse.x) + between(-0.5, 0.5);
        b.on = null; b.sit = 0; b.to = { x: Math.max(20, Math.min(s.w - 20, b.x + Math.cos(a) * 260)), y: Math.max(30, Math.min(s.floor - 30, b.y + Math.sin(a) * 200)) };
        b.hurry = 1;
      }
      const dx = to.x - b.x, dy = to.y - b.y, d = Math.hypot(dx, dy);
      b.hurry = Math.max(0, (b.hurry || 0) - dt * 0.7);
      if (d < 5 && b.on) {
        rest = true; b.x = to.x; b.y = to.y; b.vx = b.vy = 0;
        b.sit = b.sit || between(5, 11); if ((b.sit -= dt) <= 0) goSomewhere(s, b);
      } else {
        const v = (70 + b.hurry * 150) * Math.min(1, d / 40 + 0.25), wild = Math.min(1, d / 70);
        b.vx += ((dx / (d || 1)) * v + Math.sin(s.t * 3.1 + b.phase) * 45 * wild - b.vx) * dt * 4;
        b.vy += ((dy / (d || 1)) * v + Math.sin(s.t * 5.3 + b.phase * 2) * 70 * wild - b.vy) * dt * 4;
        b.x += b.vx * dt; b.y += b.vy * dt;
        if (!b.on && d < 25) goSomewhere(s, b);
      }
      const open = rest ? 0.35 + 0.3 * Math.sin(s.t * 1.8 + b.phase) : 0.25 + 0.75 * Math.abs(Math.sin(s.t * 13 + b.phase));
      ctx.save(); ctx.translate(b.x, b.y); ctx.rotate(rest ? 0 : Math.max(-0.6, Math.min(0.6, b.vx / 120)));
      for (const m of [1, -1]) {
        ctx.save(); ctx.scale(m * open, 1);
        ctx.fillStyle = b.wing[0]; ctx.strokeStyle = b.wing[1]; ctx.lineWidth = 1;
        for (const [cx, cy, rx, ry, a] of [[5, -4, 5.4, 3.8, -0.6], [4, 2.6, 3.8, 3, 0.6]]) { ctx.beginPath(); ctx.ellipse(cx, cy, rx, ry, a, 0, 6.283); ctx.fill(); ctx.stroke(); }
        ctx.restore();
      }
      ctx.strokeStyle = b.wing[1]; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(0, -5); ctx.lineTo(0, 4); ctx.stroke();
      ctx.lineWidth = 0.6; ctx.beginPath(); ctx.moveTo(0, -5); ctx.lineTo(-2.4, -9); ctx.moveTo(0, -5); ctx.lineTo(2.4, -9); ctx.stroke();
      ctx.restore();
    }

    return stage(canvas, {
      make,
      moved(s, from) {
        const { mouse } = s, dx = mouse.x - from.x;
        for (const c of s.cards) {
          if (mouse.y < c.top - 34 || mouse.y > c.top + 14) continue;
          for (const p of c.own.plants) {
            const x = c.left + p.at * c.width;
            // brushed: the pointer is close, or went past between two events
            if (Math.abs(mouse.x - x) > 16 && (from.x - x) * (mouse.x - x) > 0) continue;
            p.v += Math.max(-9, Math.min(9, dx * 0.7));
            if (p.kind === 'dandelion' && p.grown >= 1 && Math.abs(dx) > 1) blow(p, tip(s, c, p), Math.sign(dx));
          }
        }
      },
      draw(s, dt) {
        const { ctx } = s;
        for (const c of s.cards) for (const p of c.own.plants) {
          p.grown = Math.min(1, p.grown + GROW * dt);
          p.v += (-p.bend * 60 - p.v * 4.5) * dt; p.bend = Math.max(-1.2, Math.min(1.2, p.bend + p.v * dt));
          if (p.grown > 0) drawPlant(s, p, tip(s, c, p));
        }
        seeds = seeds.filter((f) => (f.life -= dt * 0.28) > 0);
        ctx.strokeStyle = s.dark ? '#f0f0fa' : '#6d7890'; ctx.lineWidth = 0.7;
        for (const f of seeds) {
          f.vx += (14 - f.vx) * dt * 0.7; f.vy += (Math.sin(s.t * 1.5 + f.phase) * 10 - 6 - f.vy) * dt;
          f.x += f.vx * dt; f.y += f.vy * dt;
          ctx.globalAlpha = Math.min(1, f.life * 1.5) * 0.85;
          ctx.beginPath(); ctx.moveTo(f.x, f.y + 5); ctx.lineTo(f.x, f.y); for (const a of [-2.6, -1.3, 0, 1.3, 2.6]) { ctx.moveTo(f.x, f.y); ctx.lineTo(f.x + a, f.y - 2.6); } ctx.stroke();
        }
        ctx.globalAlpha = 1;
        if (s.dark) {
          while (fireflies.length < (s.w < 700 ? 9 : 18)) fireflies.push({ x: between(0, s.w), y: between(0.1, 1) * s.floor, phase: between(0, 6), pace: between(0.5, 1.1) });
          for (const f of fireflies) {
            f.x += Math.sin(s.t * 0.5 * f.pace + f.phase * 3) * 16 * dt; f.y += Math.cos(s.t * 0.7 * f.pace + f.phase * 5) * 13 * dt;
            const glow = Math.max(0, Math.sin(s.t * f.pace * 1.5 + f.phase)) ** 2;
            if (glow < 0.02) continue;
            const g = ctx.createRadialGradient(f.x, f.y, 0, f.x, f.y, 11);
            g.addColorStop(0, `rgba(233,255,130,${0.95 * glow})`); g.addColorStop(0.18, `rgba(214,245,90,${0.6 * glow})`); g.addColorStop(1, 'rgba(190,230,60,0)');
            ctx.fillStyle = g; ctx.beginPath(); ctx.arc(f.x, f.y, 11, 0, 6.283); ctx.fill();
          }
        } else {
          while (butterflies.length < (s.w < 700 ? 2 : 4)) {
            const b = { x: pick([-20, s.w + 20]), y: between(0.1, 0.6) * s.h, vx: 0, vy: 0, phase: between(0, 6), wing: wings[butterflies.length] };
            butterflies.push(b); goSomewhere(s, b);
          }
          for (const b of butterflies) butterfly(s, b, dt);
        }
      },
    });
  });
</script>

<canvas class="meadow" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  canvas { position: fixed; inset: 0; z-index: 30; pointer-events: none; }
</style>
