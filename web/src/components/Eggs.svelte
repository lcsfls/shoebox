<script>
  // Easter: a bunny hops along a card now and then and leaves eggs lying on
  // it. An egg wobbles when the pointer comes near; touched, it hatches, and
  // the chick runs off.
  import { onMount } from 'svelte';
  import { stage, between, pick, rate } from '../lib/stage.js';

  let canvas = $state();
  const paints = [['#e86a8a', '#ffe3ea'], ['#4aa3c7', '#e2f5fc'], ['#e0a32e', '#fff2cf'], ['#7b62c4', '#ece4ff'], ['#5d9e4a', '#e6f6de']];
  const HOP = 0.42; // seconds a hop takes, with the rest after it

  onMount(() => {
    const speed = rate();
    let bunny = null, next = 2.5, chicks = [], shells = [];

    function come(s) {
      const fit = s.cards.filter((c) => c.top > 40 && c.top < s.floor - 10 && c.width > 220);
      if (!fit.length) return;
      const card = pick(fit), right = Math.random() < 0.5;
      bunny = { el: card.el, x: right ? 14 : card.width - 14, dir: right ? 1 : -1, hop: 0, seen: 0, step: between(26, 36), scared: false };
    }
    function drawBunny(s, x, y, b, lift) {
      const { ctx } = s, fur = s.dark ? '#d8c5ad' : '#9a7757', light = s.dark ? '#fff8ee' : '#f3e6d6';
      ctx.save();
      ctx.translate(x, y - lift); ctx.scale(b.dir, 1); ctx.rotate(lift > 0 ? (b.hop < 0.35 ? -0.2 : 0.14) : 0);
      ctx.fillStyle = light; ctx.beginPath(); ctx.arc(-10, -7, 3.4, 0, 6.283); ctx.fill(); // tail
      ctx.fillStyle = fur;
      const oval = (cx, cy, rx, ry, a = 0) => { ctx.beginPath(); ctx.ellipse(cx, cy, rx, ry, a, 0, 6.283); ctx.fill(); };
      oval(-2, -8, 9.5, 7.2, -0.12); // body
      oval(-6, -2, 5.5, 2.2, lift > 2 ? 0.6 : 0); oval(6, -2, 2, 3.4, lift > 2 ? -0.7 : 0); // feet
      oval(8, -15, 5.6, 5); // head
      const ear = lift > 2 ? -0.75 : -0.25 + Math.sin(s.t * 3) * 0.06;
      oval(5.2, -23, 1.9, 6.4, ear); oval(8, -23.5, 1.9, 6.4, ear + 0.25);
      ctx.fillStyle = '#f0a7a7'; oval(8, -23.5, 0.8, 4.4, ear + 0.25); oval(13.4, -14.6, 1, 0.8);
      ctx.fillStyle = '#2b1d10'; oval(9.6, -16.4, 1, 1.2);
      ctx.restore();
    }
    function drawEgg(ctx, x, y, e) {
      ctx.save();
      ctx.translate(x, y); ctx.rotate(Math.sin(e.shake * 26) * Math.min(0.3, e.nervous)); ctx.scale(e.size, e.size);
      ctx.beginPath(); ctx.moveTo(0, 0);
      ctx.bezierCurveTo(-8, 0, -7.4, -9, -3.6, -13); ctx.bezierCurveTo(-1.6, -15, 1.6, -15, 3.6, -13); ctx.bezierCurveTo(7.4, -9, 8, 0, 0, 0);
      ctx.fillStyle = e.paint[0]; ctx.fill(); ctx.clip();
      ctx.strokeStyle = ctx.fillStyle = e.paint[1]; ctx.lineWidth = 1.5;
      if (e.kind === 'dots') for (const [a, b] of [[-3, -3], [2, -4], [-1, -8], [4, -8], [-5, -8], [1, -12]]) { ctx.beginPath(); ctx.arc(a, b, 1.2, 0, 6.283); ctx.fill(); }
      else for (const b of [-4, -9]) {
        ctx.beginPath(); ctx.moveTo(-9, b);
        if (e.kind === 'zigzag') for (let i = 0; i < 9; i++) ctx.lineTo(-8 + i * 2, b + (i % 2 ? 1.6 : -1.6)); else ctx.lineTo(9, b);
        ctx.stroke();
      }
      ctx.fillStyle = 'rgba(255,255,255,0.35)'; ctx.beginPath(); ctx.ellipse(-2.6, -9.5, 1.2, 2.6, 0.4, 0, 6.283); ctx.fill();
      ctx.restore();
    }
    function drawChick(s, c) {
      const { ctx } = s, bob = c.wait > 0 ? Math.abs(Math.sin(c.age * 9)) * 1.6 : Math.abs(Math.sin(c.age * 18)) * 2;
      ctx.save();
      ctx.globalAlpha = c.life; ctx.translate(c.x, c.y - bob); ctx.scale(c.dir, 1);
      ctx.strokeStyle = '#e07b1a'; ctx.lineWidth = 1.1;
      const leg = c.wait > 0 ? 0 : Math.sin(c.age * 24) * 2;
      ctx.beginPath(); ctx.moveTo(-1.5, -3); ctx.lineTo(-1.5 + leg, bob); ctx.moveTo(1.5, -3); ctx.lineTo(1.5 - leg, bob); ctx.stroke();
      ctx.fillStyle = '#ffd23e'; ctx.beginPath(); ctx.ellipse(0, -6.5, 5.6, 4.8, 0, 0, 6.283); ctx.arc(3, -12, 3.7, 0, 6.283); ctx.fill();
      ctx.fillStyle = '#f0b51f'; ctx.beginPath(); ctx.ellipse(-1.6, -6.6, 2.8, 2, -0.4 + Math.sin(c.age * 20) * 0.3, 0, 6.283); ctx.fill();
      ctx.fillStyle = '#e07b1a'; ctx.beginPath(); ctx.moveTo(6.2, -12.8); ctx.lineTo(9, -11.6); ctx.lineTo(6.2, -10.6); ctx.fill();
      ctx.fillStyle = '#2b1d10'; ctx.beginPath(); ctx.arc(4, -12.8, 0.8, 0, 6.283); ctx.fill();
      ctx.restore();
    }

    return stage(canvas, {
      make: () => ({ eggs: [] }),
      draw(s, dt) {
        const { ctx, mouse } = s;
        for (const c of s.cards) c.own.eggs = c.own.eggs.filter((e) => {
          const x = c.left + e.at * c.width, y = c.ground(e.at * c.width);
          const far = mouse ? Math.hypot(mouse.x - x, mouse.y - (y - 7)) : 999;
          e.nervous += ((far < 60 ? 0.28 : 0) - e.nervous) * dt * 6; e.shake += dt;
          e.size = Math.min(1, e.size + dt * 3);
          if (far < 14 && e.size === 1) {
            chicks.push({ x, y, card: c.el, wait: 0.9, age: 0, vy: 0, life: 1, dir: e.at < 0.5 ? -1 : 1, end: e.at < 0.5 ? c.left : c.right });
            for (const m of [-1, 1]) shells.push({ x, y: y - 7, vx: m * between(25, 55), vy: -between(60, 100), turn: 0, m, paint: e.paint, life: 1 });
            return false;
          }
          drawEgg(ctx, x, y, e);
          return true;
        });

        shells = shells.filter((f) => (f.life -= dt * 0.8) > 0);
        for (const f of shells) {
          f.vy += 320 * dt; f.x += f.vx * dt; f.y += f.vy * dt; f.turn += f.m * 5 * dt;
          ctx.save(); ctx.globalAlpha = f.life; ctx.translate(f.x, f.y); ctx.rotate(f.turn);
          ctx.fillStyle = f.paint[0]; ctx.beginPath(); ctx.arc(0, 0, 6, 0, 3.1416); ctx.lineTo(-3, -2.5); ctx.lineTo(0, 0); ctx.lineTo(3, -2.5); ctx.fill();
          ctx.restore();
        }
        chicks = chicks.filter((c) => c.life > 0);
        for (const c of chicks) {
          c.age += dt;
          if (c.wait > 0) c.wait -= dt;
          else {
            c.x += c.dir * 95 * dt;
            const on = !c.vy && s.cards.find((k) => k.el === c.card);
            if (on) c.y = on.ground(c.x - on.left);
            if ((c.x - c.end) * c.dir > -3) { c.vy = c.vy || -90; c.vy += 420 * dt; c.y += c.vy * dt; c.life -= dt * 1.1; }
          }
          if (c.life > 0) drawChick(s, c);
        }

        if (!bunny) { if ((next -= dt * speed) < 0) { next = 4; come(s); } return; }
        const card = s.cards.find((c) => c.el === bunny.el);
        if (!card) { bunny = null; next = between(8, 16); return; }
        const b = bunny;
        if (mouse && Math.hypot(mouse.x - card.left - b.x, mouse.y - card.top + 10) < 75) b.scared = true;
        b.seen = Math.min(1, b.seen + dt * 3);
        b.hop += dt * (b.scared ? 1.9 : 1);
        const up = Math.min(1, b.hop / 0.3), x = b.x + b.dir * b.step * up;
        const left = b.dir > 0 ? card.width - 12 - x : x - 12;
        ctx.globalAlpha = Math.min(b.seen, Math.max(0, Math.min(1, left / 30)));
        drawBunny(s, card.left + x, card.ground(x), b, Math.sin(up * Math.PI) * 11);
        ctx.globalAlpha = 1;
        if (b.hop < HOP + (b.pause || 0)) return;
        b.x += b.dir * b.step; b.hop = 0; b.pause = !b.scared && Math.random() < 0.15 ? between(0.5, 1.4) : 0;
        if (left <= 4) { bunny = null; next = between(14, 28); return; }
        const all = s.cards.reduce((n, c) => n + c.own.eggs.length, 0), at = (b.x - b.dir * 14) / card.width;
        if (all < 9 && card.own.eggs.length < 4 && at > 0.04 && at < 0.96 && Math.random() < 0.22 && !card.own.eggs.some((e) => Math.abs(e.at - at) * card.width < 40)) {
          card.own.eggs.push({ at, size: 0.1, shake: 0, nervous: 0.25, paint: pick(paints), kind: pick(['dots', 'zigzag', 'stripes']) });
        }
      },
    });
  });
</script>

<canvas class="eggs" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  canvas { position: fixed; inset: 0; z-index: 30; pointer-events: none; }
</style>
