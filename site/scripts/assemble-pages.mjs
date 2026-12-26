// Puts the site and the docs into one folder for GitHub Pages:
//
//   <out>/        the site (site/dist)
//   <out>/docs/   the docs (docs/.vitepress/dist, built with DOCS_BASE=<base>/docs/)
//
// The docs used to be served at <base>/, so every old docs address gets a
// small page that sends the reader to the same page under <base>/docs/, and
// files people may link to directly (llms.txt, openapi.json, screenshots,
// Markdown copies) are copied to their old address as well. The site wins
// where both have a file, such as index.html.
//
// Usage: node assemble-pages.mjs <site dist> <docs dist> <out> <base>

import { constants, copyFileSync, cpSync, mkdirSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, relative, sep } from 'node:path';

const [siteDist, docsDist, out, rawBase = '/'] = process.argv.slice(2);
if (!siteDist || !docsDist || !out) {
  console.error('usage: assemble-pages.mjs <site dist> <docs dist> <out> <base>');
  process.exit(2);
}
const base = rawBase.replace(/\/?$/, '/');

rmSync(out, { recursive: true, force: true });
cpSync(siteDist, out, { recursive: true });
cpSync(docsDist, join(out, 'docs'), { recursive: true });

// Files that belong to the docs build itself and make no sense at the old path.
const skip = new Set(['404.html', 'hashmap.json', 'vp-icons.css', 'sitemap.xml']);

function* walk(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) yield* walk(path);
    else yield path;
  }
}

const escape = (s) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;');

function redirectPage(target) {
  const href = escape(target);
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Moved to the docs</title>
<meta name="robots" content="noindex">
<link rel="canonical" href="${href}">
<meta http-equiv="refresh" content="0; url=${href}">
<script>location.replace(${JSON.stringify(target)} + location.search + location.hash)</script>
</head>
<body><p>This page moved to <a href="${href}">${href}</a>.</p></body>
</html>
`;
}

let redirects = 0, copies = 0;
for (const file of walk(docsDist)) {
  const rel = relative(docsDist, file).split(sep).join('/');
  if (skip.has(rel) || rel.startsWith('assets/')) continue;
  const dest = join(out, rel);
  mkdirSync(dirname(dest), { recursive: true });
  // Never overwrite: where the site has its own file, it wins. The exclusive
  // flags make the check and the write one step.
  try {
    if (rel.endsWith('.html')) {
      // cleanUrls: guides/compare.html is served as /guides/compare.
      const page = rel.endsWith('index.html') ? rel.slice(0, -'index.html'.length) : rel.slice(0, -'.html'.length);
      writeFileSync(dest, redirectPage(`${base}docs/${page}`), { flag: 'wx' });
      redirects++;
    } else {
      copyFileSync(file, dest, constants.COPYFILE_EXCL);
      copies++;
    }
  } catch (err) {
    if (err.code !== 'EEXIST') throw err;
  }
}
console.log(`assembled ${out}: ${redirects} redirect pages, ${copies} files copied to their old docs address`);
