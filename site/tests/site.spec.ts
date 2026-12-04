import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const pages = ['', 'changelog/', 'pterodactyl-alternative/'];

/** Collects page errors and console errors while a test runs. */
function watchErrors(page: Page) {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  return errors;
}

/** Scrolls to the bottom in steps, so scroll-triggered reveals run. */
async function scrollThrough(page: Page) {
  await page.evaluate(async () => {
    const step = innerHeight / 2;
    for (let y = 0; y < document.documentElement.scrollHeight; y += step) {
      scrollTo(0, y);
      await new Promise((r) => setTimeout(r, 60));
    }
    scrollTo(0, document.documentElement.scrollHeight);
  });
}

for (const path of pages) {
  test.describe(`/${path}`, () => {
    test('loads cleanly and shows everything once scrolled', async ({ page }) => {
      const errors = watchErrors(page);
      const res = await page.goto(path);
      expect(res?.status()).toBe(200);
      await expect(page.locator('h1')).toHaveCount(1);
      await scrollThrough(page);
      // Reveals (global.css) must all end visible.
      await expect.poll(() => page.locator('[data-reveal]:not(.is-in)').count()).toBe(0);
      await expect.poll(() => page.evaluate(() =>
        [...document.querySelectorAll('[data-reveal]')].filter((e) => getComputedStyle(e).opacity !== '1').length,
      ), { timeout: 4000 }).toBe(0);
      // Nothing may make the page scroll sideways.
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      expect(errors).toEqual([]);
    });

    test('has the metadata search engines and link previews read', async ({ page }) => {
      await page.goto(path);
      const title = await page.title();
      expect(title.length).toBeGreaterThan(10);
      expect(title.length).toBeLessThanOrEqual(70);
      const description = await page.locator('meta[name="description"]').getAttribute('content');
      expect(description?.length).toBeGreaterThan(50);
      expect(description!.length).toBeLessThanOrEqual(170);
      await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', new RegExp(`/gamepanel/${path}$`));
      await expect(page.locator('meta[property="og:image"]')).toHaveAttribute('content', /\/og\.png$/);
      await expect(page.locator('meta[name="robots"]')).toHaveCount(0);
    });

    test('passes axe accessibility checks', async ({ page, browserName, isMobile }) => {
      test.skip(browserName !== 'chromium' || isMobile, 'axe runs once per page');
      await page.goto(path);
      await scrollThrough(page);
      await page.waitForTimeout(3000); // let reveals finish, so contrast is measured at rest
      const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
      expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)).toEqual([]);
    });
  });
}

test('scroll-driven animations attach wherever the browser supports them', async ({ page }) => {
  // Safari once dropped these silently, because the minifier folded the
  // timeline into the animation shorthand (see global.css).
  await page.goto('');
  const r = await page.evaluate(() => ({
    supported: CSS.supports('animation-timeline: scroll()'),
    names: document.getAnimations().map((a) => (a as CSSAnimation).animationName),
  }));
  test.skip(!r.supported, 'no scroll-driven animations in this browser');
  expect(r.names).toEqual(expect.arrayContaining(['nav-dock', 'flatten']));
});

test('the tour pins on wide screens and stays a list on narrow ones', async ({ page, isMobile }) => {
  await page.goto('');
  await page.locator('#tour').scrollIntoViewIfNeeded();
  if (isMobile) await expect(page.locator('.tours.is-pinned')).toHaveCount(0);
  else await expect(page.locator('.tours.is-pinned')).toHaveCount(1);
});

test('copy buttons carry the exact commands', async ({ page }) => {
  await page.goto('');
  const install = await page.locator('.install button[data-copy]').getAttribute('data-copy');
  expect(install).toMatch(/^curl -fsSL https:\/\/github\.com\/.+\/install\.sh \| sudo bash$/);
  for (const cmd of await page.locator('#migrate button[data-copy]').evaluateAll((b) => b.map((x) => x.getAttribute('data-copy')))) {
    expect(cmd).toBeTruthy();
    expect(cmd).not.toContain('$ ');
  }
});

test('missing pages get the 404 page, which search engines skip', async ({ page }) => {
  const res = await page.goto('no-such-page/');
  expect(res?.status()).toBe(404);
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex');
});

test('the changelog never lists a version newer than the one announced', async ({ page }) => {
  await page.goto('');
  const announced = (await page.locator('.nav-ver').textContent())!.replace(/^v/, '').trim();
  await page.goto('changelog/');
  const latest = await page.locator('.release').first().getAttribute('id');
  expect(latest).toBe(`v${announced}`);
});
