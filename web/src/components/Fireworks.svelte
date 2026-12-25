<script>
  // New Year: rockets now and then, a few to begin with, many in the first
  // minutes of the year, and one wherever an empty spot is clicked.
  import { onMount } from 'svelte';
  import { stage, between, pick } from '../lib/stage.js';

  let canvas = $state();
  const bright = [['#ffd65c', '#fff3c4'], ['#ff6b6b', '#ffc2a8'], ['#6fd3ff', '#d6f4ff'], ['#b48cff', '#efe0ff'], ['#7be495', '#dcffe4'], ['#ff8ad1', '#ffe0f3']];
  // on a light page the sparks have to be darker than the paper
  const deep = [['#c98a00', '#e0a92e'], ['#cf2e2e', '#e86a4a'], ['#0f7fb8', '#48a7d6'], ['#6b3fc4', '#9a74e0'], ['#1f8f4a', '#54b878'], ['#c42a86', '#e069b0']];

  onMount(() => {
    let rockets = [], sparks = [], next = 0.4, opening = 5;

    function launch(s, x = between(0.12, 0.88) * s.w, y = between(0.1, 0.45) * s.h) {
      if (rockets.length > 12) return;
      const from = s.floor + 10, time = between(0.75, 1.05);
      rockets.push({ x0: x + between(-60, 60), x, y0: from, y, age: 0, time, colors: pick(s.dark ? bright : deep) });
    }
    function burst(r) {
      const kind = pick(['ball', 'ball', 'ring', 'willow']), n = kind === 'ring' ? 44 : 90, power = between(230, 360) * Math.min(1, innerWidth / 900 + 0.2), tilt = between(0.35, 1);
      for (let i = 0; i < n && sparks.length < 900; i++) {
        const a = (i / n) * 6.283 + between(-0.05, 0.05), v = power * (kind === 'ring' ? 1 : Math.sqrt(Math.random()));
        sparks.push({ x: r.x, y: r.y, vx: Math.cos(a) * v, vy: Math.sin(a) * v * (kind === 'ring' ? tilt : 1), drag: kind === 'willow' ? 1.5 : 2.1, fall: kind === 'willow' ? 85 : 55,
          life: between(0.8, 1.15), fade: kind === 'willow' ? 0.36 : 0.52, color: pick(r.colors), size: between(1.5, 2.8), glitter: Math.random() < 0.35 });
      }
    }
    return stage(canvas, {
      pressed(s, e) {
        if (!e.target.closest?.('a, button, input, select, textarea, label, summary, [role="dialog"]')) launch(s, e.clientX, e.clientY);
      },
      draw(s, dt) {
        const { ctx } = s;
        if ((next -= dt) < 0) {
          launch(s);
          const d = new Date(), midnight = d.getMonth() === 0 && d.getDate() === 1 && d.getHours() === 0 && d.getMinutes() < 10;
          next = opening-- > 0 ? between(0.3, 0.7) : midnight ? between(0.25, 0.8) : between(3.5, 8);
        }
        ctx.lineCap = 'round';
        if (s.dark) ctx.globalCompositeOperation = 'lighter';
        rockets = rockets.filter((r) => {
          r.age += dt;
          const at = (p) => { const e = 1 - (1 - p) ** 2; return [r.x0 + (r.x - r.x0) * e, r.y0 + (r.y - r.y0) * e]; };
          const p = r.age / r.time;
          if (p >= 1) { burst(r); return false; }
          ctx.strokeStyle = r.colors[1]; ctx.globalAlpha = 0.8; ctx.lineWidth = 1.8;
          ctx.beginPath(); ctx.moveTo(...at(Math.max(0, p - 0.09))); ctx.lineTo(...at(p)); ctx.stroke();
          return true;
        });
        sparks = sparks.filter((f) => (f.life -= f.fade * dt) > 0);
        for (const f of sparks) {
          const slow = Math.exp(-f.drag * dt);
          f.vx *= slow; f.vy = f.vy * slow + f.fall * dt;
          f.x += f.vx * dt; f.y += f.vy * dt;
          ctx.globalAlpha = Math.min(1, f.life * 1.6) * (f.glitter && f.life < 0.55 ? between(0.2, 1) : 1);
          ctx.strokeStyle = f.color; ctx.lineWidth = f.size;
          ctx.beginPath(); ctx.moveTo(f.x - f.vx * 0.09, f.y - f.vy * 0.09); ctx.lineTo(f.x, f.y); ctx.stroke();
        }
      },
    });
  });
</script>

<canvas class="fireworks" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  canvas { position: fixed; inset: 0; z-index: 30; pointer-events: none; }
</style>
