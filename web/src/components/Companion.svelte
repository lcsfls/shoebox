<script>
  // The seasonal companion: a little shoebox in the corner, with a hat for
  // the season. It blinks, hops when documents have finished reading, and says
  // something when tapped. Switched in Settings → General.
  import { counts, user } from '../lib/stores.js';
  import { season, edition, greeting, now } from '../lib/season.js';

  const lines = {
    halloween: [
      'Boo! Only me, the shoebox.',
      'The scariest thing in here is the tax folder.',
      'Cobwebs in the corners? Sweep them away with the pointer.',
      'The spider is shy. Get close and it climbs back up.',
      'Nothing gets lost in the dark here, just search for it.',
      'Sweets go in the other box. Letters go in here.',
    ],
    winter: [
      'Everything is filed. Time for a hot chocolate.',
      'Snow can wait. Letters can too, I keep them dry.',
      'Tip: drop a whole stack of PDFs on me, I read them one by one.',
      'Receipts for the presents? Scan them, I find them again in January.',
      'Warranty papers for the new gadgets go in here too.',
      'Move the pointer along a snowy edge, from left to right.',
    ],
    newyear: [
      'My resolution: file everything on the day it comes.',
      'Click on an empty spot. I have rockets left.',
      'New year, new folder. It makes itself, by the way.',
      'The tax papers for last year? I kept them together.',
      'All the paper I read this year, and not a single paper cut.',
    ],
    easter: [
      'Looking for eggs? I only find letters. Try the search.',
      'Touch an egg with the pointer. Gently.',
      'The bunny is not mine. It just comes by.',
      'I hide nothing. It is all in the archive.',
      'Spring cleaning: scan it, then it can go.',
    ],
    summer: [
      'Off on holiday? I look after the post.',
      'Travel insurance, passport copy: I have them on the phone, too.',
      'Brush through the meadow. The dandelions like it.',
      'Sunglasses for a box. Why not.',
      'Paper likes shade. I am all shade inside.',
    ],
  };
  const scarves = { halloween: '#6a3f8f', winter: '#2f6f5e', newyear: '#2c3e78', easter: '#d98cab', summer: '#e8843c' };

  let sayings = $derived(lines[$edition] || lines.winter);

  let bubble = $state('');
  let scarf = $derived(scarves[$edition] || scarves.winter);
  let hop = $state(false);
  let blink = $state(false);
  let greeted = false;
  let next = 0;
  let wasBusy = 0;
  let timer;

  function say(text, ms = 4500) {
    bubble = text;
    clearTimeout(timer);
    timer = setTimeout(() => (bubble = ''), ms);
  }
  function jump() { hop = false; requestAnimationFrame(() => (hop = true)); }
  function tap() {
    jump();
    const hello = greeting($edition, $now);
    if (!greeted && hello.startsWith('Happy')) { greeted = true; say(`${hello}, ${$user?.name?.split(' ')[0] || 'you'}!`); return; }
    say(sayings[next++ % sayings.length]);
  }

  // a hop and a word when the reading is done
  $effect(() => {
    const busy = $counts.busy || 0;
    if (wasBusy > 0 && busy === 0) { jump(); say('Done reading. Have a look in Review.'); }
    wasBusy = busy;
  });
  $effect(() => {
    const id = setInterval(() => { blink = true; setTimeout(() => (blink = false), 160); }, 4200 + Math.random() * 2000);
    return () => { clearInterval(id); clearTimeout(timer); };
  });
</script>

<div class="companion">
  {#if bubble}<p class="bubble" role="status">{bubble}</p>{/if}
  <button class="buddy" class:hop onanimationend={() => (hop = false)} onclick={tap} aria-label="The shoebox companion">
    <svg viewBox="0 0 64 64" width="56" height="56" aria-hidden="true">
      <!-- box -->
      <rect x="10" y="30" width="44" height="28" rx="4" fill="#b9874f" />
      <rect x="10" y="30" width="44" height="28" rx="4" fill="url(#shade)" />
      <rect x="7" y="25" width="50" height="9" rx="3" fill="#cf9c62" />
      <!-- scarf -->
      <path d="M12 36 h40 v4 h-40z" fill={scarf} />
      <path d="M42 39 l6 0 l-1 10 l-4 0z" fill={scarf} />
      <path d="M43 46 h4 M43 48 h4" stroke="#e9e2d0" stroke-width="1" />
      <!-- face -->
      {#if $edition === 'summer'}
        <path d="M14 43 h36" stroke="#22303c" stroke-width="1.6" /><path d="M19.5 42.5 h11 v3.5 a5.5 4.5 0 0 1 -11 0z M33.5 42.5 h11 v3.5 a5.5 4.5 0 0 1 -11 0z" fill="#22303c" />
        <path d="M22 44 l3 0 -2 3.5z M36 44 l3 0 -2 3.5z" fill="#fff" opacity=".35" />
      {:else if blink}
        <path d="M23 46 h5 M36 46 h5" stroke="#2b1d10" stroke-width="2" stroke-linecap="round" />
      {:else}
        <circle cx="25.5" cy="46" r="2.6" fill="#2b1d10" /><circle cx="38.5" cy="46" r="2.6" fill="#2b1d10" />
        <circle cx="26.4" cy="45.1" r="0.8" fill="#fff" /><circle cx="39.4" cy="45.1" r="0.8" fill="#fff" />
      {/if}
      <path d="M28.5 51.5 q3.5 3 7 0" stroke="#2b1d10" stroke-width="1.8" fill="none" stroke-linecap="round" />
      <circle cx="20" cy="51" r="2.4" fill="#e8846b" opacity=".55" /><circle cx="44" cy="51" r="2.4" fill="#e8846b" opacity=".55" />
      <!-- hat -->
      {#if $edition === 'halloween'}
        <path d="M18 25 Q27 16 30 5 Q34 1 42 4 Q37 6 37 9 Q39 18 46 25z" fill="#3b2a4d" />
        <path d="M21 22 Q32 26 43.5 22 L46 26 H18z" fill="#ee7d1c" />
        <rect x="29.5" y="21.5" width="6" height="5" rx="1" fill="none" stroke="#ffd65c" stroke-width="1.5" />
        <ellipse cx="32" cy="26.5" rx="25" ry="3.2" fill="#2e203d" />
      {:else if $edition === 'newyear'}
        <path d="M20 26 L33 5 L44 26z" fill="#3a57b5" />
        <path d="M24.5 19 L39.8 18 L42 22.2 L22.2 23z M29.2 11.5 L36 10.8 L37.8 14.2 L27.4 14.6z" fill="#f2c84b" />
        <g class="pompom"><path d="M33 5 L28 0.5 M33 5 L33 -1 M33 5 L38 0.5 M33 5 L39 5 M33 5 L27 5" stroke="#f2c84b" stroke-width="2" stroke-linecap="round" /></g>
      {:else if $edition === 'easter'}
        <g class="pompom">
          <path d="M22 26 C14 12 17 1 22 2 C28 3 29 14 28 26z M36 26 C35 14 37 3 43 3 C48 3 49 13 42 26z" fill="#e9ddcf" />
          <path d="M23 24 C18.5 13 20 5.5 22 6 C25.5 7 26 15 25.5 24z M38.5 24 C38 15 39.5 7 42.5 7 C45 7 45 14 40.5 24z" fill="#eeb0bd" />
        </g>
        <rect x="16" y="23.5" width="32" height="4" rx="2" fill="#d98cab" />
      {:else if $edition === 'summer'}
        <path d="M19 25 C19 8 45 8 45 25z" fill="#ecc873" />
        <path d="M19.3 20.5 H44.7 L45 25 H19z" fill="#e8843c" />
        <ellipse cx="32" cy="26" rx="27" ry="3.6" fill="#e0b85c" />
      {:else}
      <path d="M14 26 q18 -26 36 0z" fill="#c0392b" />
      <path d="M22 16 q6 -6 14 -4" stroke="#a93226" stroke-width="1.4" fill="none" />
      <rect x="12" y="22" width="40" height="7" rx="3.5" fill="#f4efe6" />
      <g class="pompom"><circle cx="32" cy="10" r="5" fill="#f4efe6" /></g>
      {/if}
      <defs>
        <linearGradient id="shade" x1="0" x2="0" y1="0" y2="1">
          <stop offset="0" stop-color="#000" stop-opacity="0" /><stop offset="1" stop-color="#000" stop-opacity=".18" />
        </linearGradient>
      </defs>
    </svg>
  </button>
  <button class="off" onclick={() => season.update((s) => ({ ...s, companion: false }))} aria-label="Hide the companion" title="Hide (Settings → General brings it back)">×</button>
</div>

<style>
  .companion { position: fixed; right: 18px; bottom: 18px; z-index: 31; display: flex; flex-direction: column; align-items: flex-end; gap: 6px; pointer-events: none; }
  .companion > * { pointer-events: auto; }
  .buddy { background: none; border: 0; padding: 0; cursor: pointer; filter: drop-shadow(0 3px 4px rgba(0, 0, 0, 0.25)); transform-origin: 50% 100%; animation: sway 5s ease-in-out infinite; }
  .buddy.hop { animation: hop 0.7s cubic-bezier(0.3, 1.6, 0.5, 1); }
  .pompom { transform-origin: 32px 22px; animation: bob 2.6s ease-in-out infinite; }
  .bubble { max-width: 220px; margin: 0; padding: 8px 12px; border-radius: 12px 12px 4px 12px; background: var(--card); color: var(--ink); border: 1px solid var(--line); box-shadow: 0 4px 14px rgba(0, 0, 0, 0.15); font-size: 0.9rem; }
  .off { position: absolute; top: auto; bottom: 44px; right: -6px; width: 20px; height: 20px; border-radius: 50%; border: 1px solid var(--line); background: var(--card); color: var(--muted); font-size: 13px; line-height: 1; cursor: pointer; opacity: 0; transition: opacity 0.2s; }
  .companion:hover .off, .off:focus-visible { opacity: 1; }
  @keyframes sway { 0%, 100% { transform: rotate(-2deg); } 50% { transform: rotate(2deg); } }
  @keyframes hop { 0% { transform: translateY(0) scale(1, 1); } 30% { transform: translateY(-22px) scale(0.95, 1.06); } 60% { transform: translateY(0) scale(1.08, 0.92); } 100% { transform: translateY(0) scale(1, 1); } }
  @keyframes bob { 0%, 100% { transform: rotate(-8deg); } 50% { transform: rotate(10deg); } }
  @media (max-width: 760px) { .companion { bottom: calc(76px + env(safe-area-inset-bottom)); right: 10px; } .off { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .buddy, .pompom { animation: none; } }
</style>
