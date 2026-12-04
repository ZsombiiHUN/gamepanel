// Pinned tour (components/Tour.tsx). On wide screens the screenshot stays put
// while the four features scroll past; whichever feature crosses the middle of
// the screen becomes active, its screenshot wipes in (from below when scrolling
// down, from above when scrolling up) and a spotlight moves to the part of the
// screen that feature talks about. A rail beside the text fills as you go.
// motion/mini runs on the browser's own animation engine, springs included,
// at a fraction of the full library's size.
import { animate } from 'motion/mini';

const root = document.querySelector<HTMLElement>('[data-tour]');
const wide = matchMedia('(min-width: 1024px)');
const reduce = matchMedia('(prefers-reduced-motion: reduce)');
const wipe = [0.65, 0, 0.35, 1] as const;
const shown = 'inset(0% 0% 0% 0%)';
const below = 'inset(100% 0% 0% 0%)';
const above = 'inset(0% 0% 100% 0%)';

function setup(root: HTMLElement) {
  const steps = [...root.querySelectorAll<HTMLElement>('.tour')];
  const imgs = [...root.querySelectorAll<HTMLImageElement>('.tour-img')];
  const spot = root.querySelector<HTMLElement>('.tour-spot')!;
  const fill = root.querySelector<HTMLElement>('.tour-fill')!;
  let active = -1;

  // The first screenshot shows at once; the others load ahead of their turn.
  imgs.forEach((img, i) => {
    img.loading = 'eager';
    img.style.clipPath = i === 0 ? shown : below;
  });

  function show(i: number) {
    if (i === active) return;
    const prev = active;
    active = i;
    steps.forEach((s, k) => s.classList.toggle('is-active', k === i));
    imgs.forEach((img, k) => { img.style.zIndex = k === i ? '2' : k === prev ? '1' : '0'; });

    const img = imgs[i];
    const [x, y, w, h] = (img.dataset.spot ?? '0 0 100 100').split(' ').map(Number);
    const box = { left: `${x}%`, top: `${y}%`, width: `${w}%`, height: `${h}%` };

    if (prev === -1 || reduce.matches) {
      imgs.forEach((m, k) => { m.style.clipPath = k === i ? shown : below; });
      Object.assign(spot.style, box);
      animate(spot, { opacity: 1 }, { duration: reduce.matches ? 0 : 0.5, delay: prev === -1 ? 0.3 : 0 });
      return;
    }

    const down = i > prev;
    animate(img, { clipPath: [down ? below : above, shown], scale: [1.04, 1] }, { duration: 0.8, ease: wipe })
      .then(() => {
        if (active !== i) return;
        imgs.forEach((m, k) => { if (k !== i) m.style.clipPath = below; });
      });
    // The spotlight dims while it lets go of the old part, then springs to the new one.
    animate(spot, { ...box, opacity: [0.4, 1] }, { type: 'spring', bounce: 0.18, duration: 0.9, delay: 0.12 });
  }

  // A thin band across the middle of the screen decides which feature is active.
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) if (e.isIntersecting) show(steps.indexOf(e.target as HTMLElement));
  }, { rootMargin: '-50% 0px -50% 0px' });
  steps.forEach((s) => io.observe(s));

  // The rail fills so that its leading edge sits at the middle of the screen,
  // level with the feature being shown.
  const rail = fill.parentElement!;
  let frame = 0;
  const onScroll = () => {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const r = rail.getBoundingClientRect();
      const mid = innerHeight / 2;
      const t = Math.min(1, Math.max(0, (mid - r.top) / r.height));
      fill.style.transform = `scaleY(${t})`;
    });
  };
  addEventListener('scroll', onScroll, { passive: true });
  onScroll();
  const stopFill = () => { removeEventListener('scroll', onScroll); cancelAnimationFrame(frame); };

  show(0);
  return () => {
    io.disconnect();
    stopFill();
    steps.forEach((s) => s.classList.remove('is-active'));
    imgs.forEach((m) => { m.style.clipPath = ''; m.style.zIndex = ''; });
  };
}

if (root) {
  let teardown: (() => void) | undefined;
  const update = () => {
    teardown?.();
    teardown = wide.matches ? setup(root) : undefined;
    root.classList.toggle('is-pinned', wide.matches);
  };
  update();
  wide.addEventListener('change', update);
}
