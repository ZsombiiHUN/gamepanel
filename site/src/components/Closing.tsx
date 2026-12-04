import { docs, repo, url } from '../data/site';
import { track } from '../data/analytics';

export function Cta() {
  return (
    <section className="rule">
      <div className="wrap pad split center">
        <div className="split-head">
          <h2>Try it on a spare server tonight</h2>
          <p className="lead">
            Everything on this page works and is tested, but it’s early. Try it, and tell us what broke: that
            helps more than anything.
          </p>
        </div>
        <div className="actions">
          <a className="btn primary" href={docs('panel/installing')} {...track('install-guide', { from: 'closing' })}>Install guide</a>
          <a className="btn secondary" href={`${repo}/issues/new/choose`} {...track('report-bug')}>Report a bug</a>
          <a className="btn secondary" href={`${repo}/discussions`} {...track('discussions')}>Discussions</a>
        </div>
      </div>
    </section>
  );
}

const columns: [string, [string, string][]][] = [
  ['Product', [
    ['Why GamePanel', url('#why')], ['Tour', url('#tour')], ['Compare', url('#compare')],
    ['Changelog', url('changelog/')], ['Pterodactyl alternative', url('pterodactyl-alternative/')],
  ]],
  ['Docs', [
    ['Install', docs('panel/installing')], ['From Pterodactyl', docs('guides/from-pterodactyl')],
    ['Minecraft eggs', docs('admin/minecraft-eggs')], ['Security policy', `${repo}/blob/main/SECURITY.md`],
  ]],
  ['Community', [
    ['GitHub', repo], ['Discussions', `${repo}/discussions`], ['Issues', `${repo}/issues/new/choose`],
  ]],
];

export function Footer() {
  return (
    <footer className="footer rule">
      <div className="wrap footer-grid">
        <div>
          <p className="footer-title">GamePanel</p>
          <p className="footer-note">Open source under AGPL-3.0. Pre-alpha; the API may change.</p>
        </div>
        {columns.map(([title, links]) => (
          <nav key={title} aria-label={title}>
            <p className="footer-title">{title}</p>
            <ul>{links.map(([label, href]) => <li key={label}><a href={href}>{label}</a></li>)}</ul>
          </nav>
        ))}
      </div>
    </footer>
  );
}
