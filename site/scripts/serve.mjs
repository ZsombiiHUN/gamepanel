// A small static server for tests and audits: serves <dir> under <base>, the
// way GitHub Pages serves the site, with index.html for folders and 404.html
// for anything missing.
//
// Usage: node scripts/serve.mjs [dir=dist] [port=4600] [base=/gamepanel/]

import { createServer } from 'node:http';
import { createReadStream, statSync } from 'node:fs';
import { extname, join, normalize, resolve } from 'node:path';

const [dir = 'dist', port = '4600', rawBase = '/gamepanel/'] = process.argv.slice(2);
const root = resolve(dir);
const base = rawBase.replace(/\/?$/, '/');
const types = {
  '.html': 'text/html; charset=utf-8', '.css': 'text/css', '.js': 'text/javascript', '.mjs': 'text/javascript',
  '.json': 'application/json', '.svg': 'image/svg+xml', '.png': 'image/png', '.webp': 'image/webp',
  '.woff2': 'font/woff2', '.xml': 'application/xml', '.txt': 'text/plain; charset=utf-8', '.ico': 'image/x-icon',
};

function file(path) {
  try {
    const s = statSync(path);
    if (s.isDirectory()) return file(join(path, 'index.html'));
    return s.isFile() ? path : null;
  } catch {
    return (extname(path) ? null : file(`${path}.html`));
  }
}

createServer((req, res) => {
  const { pathname } = new URL(req.url ?? '/', 'http://x');
  if (pathname === base.slice(0, -1)) { res.writeHead(301, { Location: base }).end(); return; }
  let found = null;
  if (pathname.startsWith(base)) {
    const rel = normalize(decodeURIComponent(pathname.slice(base.length)));
    if (!rel.startsWith('..')) found = file(join(root, rel));
  }
  const status = found ? 200 : 404;
  found ??= file(join(root, '404.html'));
  if (!found) { res.writeHead(404).end('Not found'); return; }
  res.writeHead(status, { 'Content-Type': types[extname(found)] ?? 'application/octet-stream' });
  createReadStream(found).pipe(res);
}).listen(Number(port), '127.0.0.1', () => console.log(`Serving ${root} at http://127.0.0.1:${port}${base}`));
