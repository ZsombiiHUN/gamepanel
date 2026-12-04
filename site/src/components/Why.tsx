import type { CSSProperties } from 'react';
import { SectionHead } from './SectionHead';

const ptero = [
  ['nginx', 'Serves the website'],
  ['php-fpm', 'Runs the panel’s code'],
  ['mysqld', 'Stores your data'],
  ['redis-server', 'Keeps logins and jobs moving'],
  ['pteroq', 'Runs background jobs'],
  ['cron', 'Runs timed tasks every minute'],
];

const facts = [
  ['Your games already work', 'It runs the same eggs as Pterodactyl and Pelican: Minecraft, Rust, ARK, Valheim and many more.'],
  ['Minecraft memory, set up for you', 'The built-in Minecraft setups fit Java’s memory to the server’s limit, and check every download is genuine.'],
  ['Log in with Discord', 'Friends and helpers sign in with Discord, GitHub or a passkey. No new password to remember.'],
  ['Easy on the eyes', 'Follows your light or dark mode, and both are checked to be easy to read.'],
];

export function Why() {
  return (
    <section id="why" className="wrap pad">
      <SectionHead title="Less to set up, less to break">
        Pterodactyl needs six programs running before you even see a login page. GamePanel is one. Fewer
        moving parts means fewer updates to chase, and fewer things to fix at 2 a.m.
      </SectionHead>

      <div className="servers">
        <div className="servers-row">
          <div className="server" data-reveal>
            <div className="count"><span className="big muted-num">6</span>
              <span>programs to install and keep updated<br />just to run Pterodactyl’s panel</span></div>
            <ul className="stack">
              {ptero.map(([name, job], i) => (
                <li key={name} style={{ '--i': i } as CSSProperties}><span className="dot green" /><code>{name}</code><span className="job">{job}</span></li>
              ))}
            </ul>
            <div className="os">linux</div>
          </div>

          <div className="server ours" data-reveal>
            <div className="count"><span className="big">1</span>
              <span>program runs all of GamePanel,<br />installed with one command</span></div>
            <div className="empty">Nothing else to install or update</div>
            <div className="panel-proc">
              <span className="dot green ring" /><code>panel</code>
              <span>Website, schedules and your data, in one</span>
            </div>
            <div className="os">linux</div>
            <dl className="upkeep">
              <dt>Back up</dt><dd>Copy two files anywhere: <code>panel.db</code> and <code>panel.db.key</code></dd>
              <dt>Upgrade</dt><dd>Swap one file and restart</dd>
            </dl>
          </div>
        </div>

        <div className="dialout" data-live>
          <div className="dialout-text">
            <h3>Works behind a home router</h3>
            <p>Game machines connect out to the panel, so you only open game and SFTP ports.</p>
          </div>
          <div className="dialout-diagram" aria-hidden="true">
            <code className="box">panel</code>
            <div className="link">
              <svg width="10" height="12" viewBox="0 0 10 12"><path d="M10 0 0 6l10 6z" fill="currentColor" /></svg>
              <span className="line" />
              <span className="pulse-lane"><span className="pulse" /></span>
              <span className="link-label">connects out to the panel</span>
            </div>
            <div className="box"><strong>Your game machine</strong><span>game + SFTP ports open</span></div>
          </div>
        </div>
      </div>

      <div className="facts">
        {facts.map(([title, body]) => (
          <div key={title}><h3>{title}</h3><p>{body}</p></div>
        ))}
      </div>
    </section>
  );
}
