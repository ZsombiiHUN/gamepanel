import type { CSSProperties } from 'react';
import { docs, repo } from '../data/site';
import { CopyButton } from './CopyButton';
import { track } from '../data/analytics';
import { Tick } from './Icons';
import { SectionHead } from './SectionHead';

// When the section scrolls in, the commands appear in order and each step's
// number lights with its command (global.css, Motion). Delays in seconds.
const stepDelay = [0, 0.8, 1.2];

const steps = [
  ['Check first', 'A practice run that changes nothing. It tells you what will move and what to fix first.'],
  ['Copy everything over', 'All or nothing, so a failed import never leaves you half moved. You get a new key for each machine.'],
  ['Switch each machine', 'Your game servers keep running while you stop Wings. GamePanel picks them up and restarts each one on the same port.'],
];

// Each command is its own block with its own copy button, so nobody pastes
// all of them at once.
const commands = [
  { n: '1', d: 0, label: 'Check first', where: 'the panel machine', out: 'Result: ready',
    code: 'sudo panel import-pterodactyl \\\n  --env /var/www/pterodactyl/.env' },
  { n: '2', d: 0.8, label: 'Copy everything over', where: 'the panel machine',
    code: 'sudo panel import-pterodactyl \\\n  --env /var/www/pterodactyl/.env --apply' },
  { n: '3a', d: 1.2, label: 'Stop Wings', where: 'each game machine',
    code: 'systemctl disable --now wings' },
  { n: '3b', d: 1.5, label: 'Install the GamePanel node', where: 'each game machine',
    code: `curl -fsSL ${repo}/releases/latest/download/install.sh \\\n  | bash -s -- node --token <token> \\\n  --adopt-wings /var/lib/pterodactyl/volumes` },
];

const moves = ['Logins and two-factor', 'Worlds and files', 'Ports and addresses', 'Server settings and startup',
  'Every egg you use', 'API keys and Discord bots', 'Helpers and their permissions', 'Schedules', 'Databases',
  'Finished backups'];

export function Migrate() {
  return (
    <section id="migrate" className="rule">
      <div className="wrap pad">
        <SectionHead title="Already on Pterodactyl? Bring everything with you">
          Your players keep their logins, your servers keep their worlds and addresses, and nothing is
          reinstalled. It takes three commands.
        </SectionHead>

        <div className="migrate" data-reveal>
          <ol className="steps">
            {steps.map(([title, body], i) => (
              <li key={title} style={{ '--d': `${stepDelay[i]}s` } as CSSProperties}>
                <div className="step-rail"><span className="step-num">{i + 1}</span></div>
                <div className="step-text"><h3>{title}</h3><p>{body}</p></div>
              </li>
            ))}
          </ol>

          <div className="terminal">
            <div className="terminal-bar" aria-hidden="true"><span /><span /><span />Terminal</div>
            {commands.map((c) => (
              <div className="cmd" key={c.n} style={{ '--d': `${c.d}s` } as CSSProperties}>
                <div className="cmd-head">
                  <strong>{c.n}</strong><span>{c.label}</span><span className="where">on {c.where}</span>
                  <CopyButton text={c.code} label={`Copy step ${c.n}`} event={`copy-migrate-${c.n}`} />
                </div>
                <pre tabIndex={0}><span className="prompt">$ </span>{c.code}</pre>
                {c.out && <div className="cmd-out" style={{ '--d': `${c.d + 0.45}s` } as CSSProperties}><span className="prompt">output · </span>{c.out}</div>}
              </div>
            ))}
          </div>
        </div>

        <div className="moves">
          <div className="moves-body">
            <div className="moves-text">
              <h3>What comes with you</h3>
              <p>Everything your players and helpers would notice.</p>
            </div>
            <ul>{moves.map((m) => <li key={m}><Tick />{m}</li>)}</ul>
          </div>
          <div className="moves-foot">
            <span><span className="muted">Not brought over:</span> activity history and mounts</span>
            <span>Selling servers? Point your WHMCS, Paymenter or Blesta Pterodactyl module at GamePanel.</span>
            <a className="btn secondary" href={docs('guides/from-pterodactyl')} {...track('migration-guide')}>Read the migration guide</a>
          </div>
        </div>
      </div>
    </section>
  );
}
