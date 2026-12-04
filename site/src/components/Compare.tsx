import type { CSSProperties } from 'react';
import { url, version } from '../data/site';
import { track } from '../data/analytics';
import { Tick } from './Icons';
import { SectionHead } from './SectionHead';

// 'yes' draws a tick, 'yes:text' a tick and text, 'no' a dash; anything else
// is shown as written. Check these against each project's latest release.
type Cell = string;
type Row = [label: string, gamepanel: Cell, pterodactyl: Cell, pelican: Cell];

const products = [
  { name: 'GamePanel', version: `v${version}` },
  { name: 'Pterodactyl', version: 'Panel 1.15.2' },
  { name: 'Pelican', version: '1.0.0-rc.4' },
];

const groups: [string, Row[]][] = [
  ['The project', [
    ['Status', 'Pre-alpha', 'Stable', 'Release candidate'],
    ['Licence', 'AGPL-3.0', 'MIT', 'AGPL-3.0'],
    ['Languages', 'English', 'English', 'Many'],
  ]],
  ['Running it', [
    ['To run the panel', 'Just GamePanel', 'PHP + 5 programs', 'PHP + 2 programs'],
    ['Where data lives', 'Built in (SQLite)', 'MySQL server', 'Built in or a server'],
    ['Ports on game machines', 'Game and SFTP', '+ Wings API', '+ Wings API'],
  ]],
  ['Logging in', [
    ['Passkeys', 'yes', 'no', 'yes'],
    ['Discord and other logins', 'yes:Discord, GitHub, OIDC', 'Add-ons', 'yes'],
  ]],
  ['Features', [
    ['Install mods', 'yes:From Modrinth', 'Add-ons', 'Plugins'],
    ['Move servers between machines', 'no', 'yes', 'yes'],
    ['Panel plugins', 'no', 'Third-party', 'yes:Plugin hub'],
  ]],
];

const caveats = [
  ['It’s new', 'It hasn’t hosted real communities yet. Pterodactyl has years of real use behind it.'],
  ['Some features are missing', 'No moving servers between machines, mounts or panel plugins yet. To move a server, back it up and restore it on the other machine.'],
  ['Moving from Pterodactyl is new too', 'It’s tested against a real Pterodactyl, but hasn’t moved a big panel yet. Keep a backup.'],
  ['Linux, Docker and Modrinth only', 'No Windows game servers or CurseForge, and tools built for Pterodactyl’s console won’t connect.'],
];

function Value({ v }: { v: Cell }) {
  if (v === 'no') return <span className="no" role="img" aria-label="No" />;
  if (v === 'yes') return <Tick label="Yes" />;
  if (v.startsWith('yes:')) return <><Tick label="Yes" /><span>{v.slice(4)}</span></>;
  return <span>{v}</span>;
}

// A grid, not a <table>, so the GamePanel column can be one raised panel.
// The roles keep it readable as a table for screen readers.
export function Compare() {
  // GamePanel's ticks draw in as they scroll into view, one after another
  // (global.css, Motion); k is each tick's place in that order.
  let tick = 0;
  return (
    <section id="compare" className="rule">
      <div className="wrap pad">
        <SectionHead title="How it compares, including where it's behind">
          Checked against the latest version of each. Where GamePanel shows a dash, it really doesn’t have
          that yet: if you need it today, stay where you are.
        </SectionHead>

        <div className="cmp-scroll">
          <div className="cmp" role="table" aria-label="GamePanel compared with Pterodactyl and Pelican">
            <div role="row" className="cmp-row">
              <span role="columnheader" className="cmp-label" />
              {products.map((p, i) => (
                <div role="columnheader" key={p.name} className={i === 0 ? 'cmp-ours cmp-top' : 'cmp-cell cmp-head'}>
                  <div className="cmp-name">{p.name}</div><div className="cmp-ver">{p.version}</div>
                </div>
              ))}
            </div>
            {groups.map(([name, rows]) => (
              <div role="rowgroup" key={name} className="cmp-group">
                <div role="row" className="cmp-row cmp-group-head">
                  <span role="rowheader" className="cmp-label">{name}</span>
                  <span role="cell" className="cmp-ours" /><span role="cell" /><span role="cell" />
                </div>
                {rows.map(([label, ...values]) => (
                  <div role="row" className="cmp-row" key={label}>
                    <span role="rowheader" className="cmp-label">{label}</span>
                    {values.map((v, i) => (
                      i === 0 && v.startsWith('yes')
                        ? <span role="cell" key={i} className="cmp-ours" data-reveal style={{ '--k': tick++ } as CSSProperties}><Value v={v} /></span>
                        : <span role="cell" key={i} className={i === 0 ? 'cmp-ours' : 'cmp-cell'}><Value v={v} /></span>
                    ))}
                  </div>
                ))}
                <div className="cmp-row cmp-gap" aria-hidden="true"><span /><span className="cmp-ours" /><span /><span /></div>
              </div>
            ))}
            <div role="row" className="cmp-row">
              <span role="cell" />
              <div role="cell" className="cmp-ours cmp-foot"><a className="btn primary" href={url('#top')} {...track('install', { from: 'compare' })}>Install GamePanel</a></div>
              <span role="cell" /><span role="cell" />
            </div>
          </div>
        </div>

        <div className="caveats">
          {caveats.map(([title, body]) => <div key={title}><h3>{title}</h3><p>{body}</p></div>)}
        </div>
      </div>
    </section>
  );
}
