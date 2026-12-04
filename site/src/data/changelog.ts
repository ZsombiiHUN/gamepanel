// The changelog page's content: the repo's CHANGELOG.md, split into one entry
// per version. Only versions up to the latest release are shown, so a section
// that is written but not tagged yet stays off the site.
import { marked } from 'marked';
import raw from '../../../CHANGELOG.md?raw';
import { docs, repo, version } from './site';

export interface Release { version: string; date: string; html: string }

const newer = (a: string, b: string) => {
  const [x, y] = [a, b].map((v) => v.split('.').map(Number));
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] > y[i];
  return false;
};

// Links in the changelog are relative to the repo: docs pages go to the docs
// site, anything else to the file on GitHub.
function link(href: string) {
  if (/^[a-z]+:|^#/.test(href)) return href;
  const path = href.replace(/^\.?\//, '');
  const doc = path.match(/^docs\/(.+?)(?:\.md)?(#.*)?$/);
  if (doc) return docs(doc[1].replace(/(^|\/)index$/, '$1')) + (doc[2] ?? '');
  return `${repo}/blob/main/${path}`;
}

const renderer = new marked.Renderer();
const baseLink = renderer.link.bind(renderer);
renderer.link = (token) => baseLink({ ...token, href: link(token.href) });

export const releases: Release[] = raw
  .split(/^## /m)
  .slice(1)
  .map((section) => {
    const [head, ...body] = section.split('\n');
    const m = head.match(/^\[?(\d+\.\d+\.\d+)\]?\s*-\s*(\d{4}-\d{2}-\d{2})/);
    if (!m) return null;
    return { version: m[1], date: m[2], html: marked.parse(body.join('\n'), { renderer, async: false }) as string };
  })
  .filter((r): r is Release => r !== null && !newer(r.version, version));
