import { defineConfig } from 'astro/config';
import react from '@astrojs/react';
import sitemap from '@astrojs/sitemap';

// The marketing site. It builds to plain HTML and CSS: sections are React
// components rendered at build time, and no React is sent to the browser.
//
// SITE_BASE is the path the site is served under: /gamepanel on GitHub Pages
// (.github/workflows/docs.yml), / everywhere else. The docs are built
// separately and served under <base>/docs/.
export default defineConfig({
  site: 'https://zsombiihun.github.io',
  base: process.env.SITE_BASE ?? '/',
  trailingSlash: 'ignore',
  // One page with one stylesheet: inline it, so the first paint doesn't
  // wait for a second request.
  build: { inlineStylesheets: 'always' },
  integrations: [react(), sitemap({
    filter: (page) => page.endsWith('/') && !page.includes('/404'),
    // The docs' own sitemap, so search engines need only sitemap-index.xml.
    customSitemaps: ['https://zsombiihun.github.io/gamepanel/docs/sitemap.xml'],
  })],
});
