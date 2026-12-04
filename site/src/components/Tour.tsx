import backups from '../assets/screenshots/backups-dark.webp';
import consoleShot from '../assets/screenshots/console-dark.webp';
import files from '../assets/screenshots/files-dark.webp';
import nodes from '../assets/screenshots/nodes-dark.webp';
import { SectionHead } from './SectionHead';

const tours = [
  {
    img: consoleShot, title: 'See what your server is doing', spot: [75.7, 25.5, 22, 63],
    body: 'Start, stop and restart, type into the live console, and see CPU, memory and disk over the last 30 days.',
    ticks: ['Limits so one server can’t slow down the rest', 'See who restarted it or uploaded what', 'Schedules that say in plain words when they run'],
  },
  {
    img: files, title: 'Edit files without extra tools', spot: [18.6, 25.4, 44.4, 5.8],
    body: 'Fix a config, search every folder, drag in a whole world, unzip it, or download from a link. SFTP is still there for huge worlds.',
    ticks: ['Select and move many files at once', 'Unpack zip and tar archives', 'Install mods from Modrinth, checked to be the real file'],
  },
  {
    img: backups, title: 'Backups you can actually restore', spot: [18.6, 45.4, 79.1, 21],
    body: 'Back up before an update, lock the ones you want to keep, and restore from the same page. Keep them on the machine or in cloud storage.',
    ticks: ['Works with AWS, Cloudflare R2, Backblaze B2, Wasabi, MinIO', 'Your cloud keys stay on the panel, not on game machines', 'Download any backup to your computer'],
  },
  {
    img: nodes, title: 'Know what fits before you create a server', spot: [18.6, 17.5, 39.7, 26],
    body: 'Each machine shows its free memory, disk and ports, so you know whether there’s room for one more.',
    ticks: ['Add another machine with one command', 'Or run everything on a single machine'],
  },
];

const games = ['Paper', 'Purpur', 'Folia', 'Vanilla', 'Fabric', 'Forge', 'NeoForge', 'Velocity', 'BungeeCord',
  'Rust', 'ARK', 'Valheim', 'Discord bots', 'Databases', 'Any Pterodactyl egg'];

export function Tour() {
  return (
    <section id="tour" className="rule">
      <div className="wrap pad">
        <SectionHead title="Everything you do with a server, in one place">
          Start it, watch it, fix a config, add a mod, roll back a bad update, and let a friend help out.
          Press <kbd>Ctrl K</kbd> to jump to any server.
        </SectionHead>
        {/* On wide screens with script, the screenshot pins beside the text and
            changes as you scroll (scripts/tour.ts). Otherwise each feature shows
            its own screenshot, as before. */}
        <div className="tours" data-tour>
          <div className="tour-steps">
            <div className="tour-rail" aria-hidden="true"><span className="tour-fill" /></div>
            {tours.map((t) => (
              <div className="tour" key={t.title}>
                <div className="tour-text">
                  <h3>{t.title}</h3>
                  <p>{t.body}</p>
                  <ul>{t.ticks.map((x) => <li key={x}>{x}</li>)}</ul>
                </div>
                <figure className="frame tour-inline">
                  <img src={t.img.src} width={t.img.width} height={t.img.height} alt={t.title} loading="lazy" />
                </figure>
              </div>
            ))}
          </div>
          <div className="tour-stage">
            <figure className="frame">
              {tours.map((t) => (
                <img key={t.title} className="tour-img" src={t.img.src} width={t.img.width} height={t.img.height}
                  alt={t.title} loading="lazy" data-spot={t.spot.join(' ')} />
              ))}
              <span className="tour-spot" aria-hidden="true" />
            </figure>
          </div>
        </div>
        <div className="games">
          <h3>Games it runs</h3>
          <ul>{games.map((g) => <li key={g}>{g}</li>)}</ul>
        </div>
      </div>
    </section>
  );
}
