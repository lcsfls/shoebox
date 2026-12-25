// Cards side by side in as many columns as fit. A card keeps its column when
// something in it opens or closes, so nothing jumps to the other side.
const MIN = 540, MAX = 820, GAP = 16;

export function masonry(node) {
  let cols = 0, placed = new Map();
  function layout() {
    const cards = [...node.children];
    const n = Math.max(1, Math.min(3, cards.length, Math.floor((node.parentElement.clientWidth + GAP) / (MIN + GAP))));
    if (n !== cols || cards.some((c) => !placed.has(c)) || placed.size !== cards.length) {
      cols = n;
      placed = new Map();
      node.classList.toggle('masonry', n > 1);
      node.style.gridTemplateColumns = n > 1 ? `repeat(${n}, minmax(0, 1fr))` : '';
      node.style.maxWidth = n * MAX + (n - 1) * GAP + 'px';
      const heights = Array(n).fill(0);
      for (const c of cards) {
        const at = heights.indexOf(Math.min(...heights));
        heights[at] += c.offsetHeight + GAP;
        placed.set(c, at + 1);
        ro.observe(c);
      }
    }
    for (const [c, at] of placed) {
      c.style.gridColumn = n > 1 ? at : '';
      c.style.gridRowEnd = n > 1 ? `span ${Math.ceil(c.offsetHeight + GAP)}` : '';
    }
  }
  const ro = new ResizeObserver(layout);
  const mo = new MutationObserver(layout);
  ro.observe(node.parentElement);
  mo.observe(node, { childList: true });
  layout();
  return { destroy() { ro.disconnect(); mo.disconnect(); } };
}
