import { shots } from '../data/images';

const consoleShot = shots.console;
import { docs, installCommand, releases, repo, version } from '../data/site';
import { CopyButton } from './CopyButton';

// The screenshot rises in on load, then flattens from a tilt as you scroll
// (global.css, .lift and .shot). The canvas design shows it tilted.
export function Hero() {
  return (
    <div id="top">
      <div className="hero">
        <a className="hero-pill" href={releases}>
          <span className="badge-amber"><span className="dot" />Pre-alpha</span>
          v{version} is out <span aria-hidden="true" className="faint">→</span>
        </a>
        <h1>Host game servers without babysitting the panel</h1>
        <p className="hero-lead">
          Console, files, mods and backups for every server, right in your browser. It installs with one
          command, updates by swapping one file, and runs the Pterodactyl eggs you already use. Free and
          open source.
        </p>
        <div className="install">
          <code><span className="prompt">$ </span>{installCommand}</code>
          <CopyButton text={installCommand} label="Copy install command" />
        </div>
        <div className="actions">
          <a className="btn primary" href={docs('panel/installing')}>Read the install guide</a>
          <a className="btn secondary" href={repo}>Star on GitHub</a>
        </div>
        <p className="hero-note">
          Runs on a Linux VPS or home server. The installer sets up HTTPS for you, and you finish in the browser.
        </p>
      </div>
      <div className="stage">
        <div className="lift">
          <figure className="shot">
            <img src={consoleShot.src} srcSet={consoleShot.srcSet} sizes="(min-width: 1260px) 1200px, 96vw" width={consoleShot.width} height={consoleShot.height} fetchPriority="high"
              alt="A running Paper server in GamePanel: the live console beside CPU, memory and storage charts" />
          </figure>
        </div>
      </div>
    </div>
  );
}
