// Facts the page repeats in several places. The comparison table's versions
// live in components/Compare.tsx.

export const repo = 'https://github.com/ZsombiiHUN/gamepanel';

/**
 * The latest published release, read from GitHub at build time so the page
 * never announces a version that isn't out yet. SITE_VERSION overrides it;
 * if GitHub can't be reached, the build falls back to `fallbackVersion`.
 * release.yml reruns docs.yml once a release is published.
 */
const fallbackVersion = '0.4.1';

async function latestRelease(): Promise<string> {
  if (process.env.SITE_VERSION) return process.env.SITE_VERSION;
  try {
    const token = process.env.GITHUB_TOKEN;
    const res = await fetch('https://api.github.com/repos/ZsombiiHUN/gamepanel/releases/latest', {
      headers: { Accept: 'application/vnd.github+json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      signal: AbortSignal.timeout(8000),
    });
    if (!res.ok) throw new Error(`GitHub answered ${res.status}`);
    const { tag_name: tag } = (await res.json()) as { tag_name: string };
    return tag.replace(/^v/, '');
  } catch (err) {
    console.warn(`[site] latest release unknown (${(err as Error).message}); using ${fallbackVersion}`);
    return fallbackVersion;
  }
}

export const version = await latestRelease();
export const releases = `${repo}/releases`;
export const installCommand =
  `curl -fsSL ${repo}/releases/latest/download/install.sh | sudo bash`;

const base = import.meta.env.BASE_URL.replace(/\/?$/, '/');

/** A path on this site, with the base the site is served under. */
export const url = (path = '') => base + path.replace(/^\//, '');

/** A page in the docs, which are served under <base>/docs/. */
export const docs = (path = '') => url('docs/' + path.replace(/^\//, ''));
