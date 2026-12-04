# GamePanel website

The landing page at <https://zsombiihun.github.io/gamepanel/>, built with [Astro](https://astro.build).
The docs live in [`../docs`](../docs) and are served under `/gamepanel/docs/`.

```sh
pnpm install
pnpm dev        # http://localhost:4321
pnpm build      # type-checks, then writes dist/
```

Needs Node 22.23.4 or newer.

## How it is put together

- `src/pages/index.astro` lists the sections in order.
- Each section is a React component in `src/components/`. They are rendered to HTML at build
  time and **no React reaches the browser**. Keep it that way: interactive bits are small
  scripts (see the copy-button script in `src/layouts/Base.astro`), not hydrated components.
- `src/styles/global.css` holds every style, with the colours as CSS variables.
- `src/data/site.ts` holds the version number, the install command and link helpers. Use
  `url()` and `docs()` for links so they work under the `/gamepanel` base.
- Screenshots come from `docs/public/screenshots`; copy the `-dark` version into
  `src/assets/screenshots` when they change.

[`DESIGN.md`](DESIGN.md) is the design system: the colours, type, and the rules behind them
(colour only means state, mono only for code). Read it before changing how the page looks.

## Publishing

`.github/workflows/docs.yml` builds this site and the docs and publishes both to GitHub Pages.
`scripts/assemble-pages.mjs` puts them in one folder and leaves a redirect at every old docs
address, which used to be served from the root.

On each release, update `version` in `src/data/site.ts` and check the comparison in
`src/components/Compare.tsx` against the latest Pterodactyl and Pelican.
