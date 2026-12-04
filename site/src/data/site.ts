// Facts the page repeats in several places. Update `version` with each
// release; the comparison table's versions live in components/Compare.tsx.

export const version = '0.4.0';

export const repo = 'https://github.com/ZsombiiHUN/gamepanel';
export const releases = `${repo}/releases`;
export const installCommand =
  `curl -fsSL ${repo}/releases/latest/download/install.sh | sudo bash`;

const base = import.meta.env.BASE_URL.replace(/\/?$/, '/');

/** A path on this site, with the base the site is served under. */
export const url = (path = '') => base + path.replace(/^\//, '');

/** A page in the docs, which are served under <base>/docs/. */
export const docs = (path = '') => url('docs/' + path.replace(/^\//, ''));
