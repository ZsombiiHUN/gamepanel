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
  integrations: [react(), sitemap()],
});
