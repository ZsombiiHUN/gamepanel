import { docs, repo, url, version } from '../data/site';
import { track } from '../data/analytics';
import { Arrow, External, GitHub, Logo } from './Icons';

// Sticky top bar. At the top of the page it is transparent; as you scroll it
// docks into a frosted bar (global.css, .nav and @keyframes nav-dock).
export function Nav() {
  return (
    <header className="nav-wrap">
      <div className="nav">
        <a href={url('#top')} className="nav-brand"><Logo /><span>GamePanel</span></a>
        <a href={url('changelog/')} className="nav-ver">v{version}</a>
        <nav className="navlinks" aria-label="Main">
          <a href={url('#why')}>Features</a>
          <a href={url('#tour')}>Tour</a>
          <a href={url('#migrate')}>Migrate</a>
          <a href={url('#compare')}>Compare</a>
          <a href={docs()} {...track('docs', { from: 'nav' })}>Docs<External /></a>
        </nav>
        <div className="nav-actions">
          <a className="nav-icon" href={repo} aria-label="GamePanel on GitHub" title="GitHub" {...track('github', { from: 'nav' })}><GitHub /></a>
          <a className="nav-cta" href={url('#top')} {...track('install', { from: 'nav' })}>Install<Arrow /></a>
        </div>
      </div>
    </header>
  );
}
