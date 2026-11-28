<script setup lang="ts">
// The docs home page. Everything here is real: the install commands come from
// panel/installing.md, panel/docker.md and getting-started/quick-start.md, the
// table from guides/compare.md, the releases from CHANGELOG.md and the
// checklist from getting-started/production-checklist.md. Keep them in step.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { withBase } from 'vitepress'
import { AnimatePresence, MotionConfig, animate, motion } from 'motion-v'

const GH = 'https://github.com/ZsombiiHUN/gamepanel'

/* ---------- screenshots ---------- */

const shots = [
  { id: 'console', label: 'Console', alt: 'A running Minecraft server in GamePanel: the live console beside CPU, memory and storage charts', caption: 'Console: live output, commands, and CPU, memory and storage with 30 days of history.' },
  { id: 'servers', label: 'Servers', alt: 'The servers list with three Paper servers and their CPU, memory and disk use', caption: 'Servers: everything you can reach, with live usage and power buttons.' },
  { id: 'files', label: 'Files', alt: 'The file manager of a server', caption: 'Files: browse, edit, upload folders, compress and extract. SFTP goes straight to the node.' },
  { id: 'backups', label: 'Backups', alt: 'The backups page of a server', caption: 'Backups: make, restore and download, kept on the node or in S3.' },
  { id: 'startup', label: 'Startup', alt: 'The startup settings of a server: image, command and egg variables', caption: 'Startup: the egg’s variables, passed as environment variables and never through a shell.' },
  { id: 'eggs', label: 'Eggs', alt: 'The eggs admin page', caption: 'Eggs: Pterodactyl PTDL v1 and v2 eggs import unchanged, install scripts included.' },
  { id: 'nodes', label: 'Nodes', alt: 'The nodes admin page with node capacity and daemon version', caption: 'Nodes: capacity, connection state, and which daemon version each one runs.' },
]
const shotId = ref('console')
const shot = computed(() => shots.find((s) => s.id === shotId.value)!)
const shotDir = ref(1)
const shotTouched = ref(false)
function pickShot(id: string) {
  if (id === shotId.value) return
  shotDir.value = direction(shots, shotId.value, id)
  shotTouched.value = true
  shotId.value = id
}

/* ---------- install ---------- */

type Line = { text: string; comment?: boolean }
const installs: { id: string; label: string; lines: Line[]; note: string }[] = [
  {
    id: 'installer',
    label: 'Installer',
    lines: [
      { text: '# Debian or Ubuntu. Asks what to install: the panel, a node, or both.', comment: true },
      { text: `curl -fsSL ${GH}/releases/latest/download/install.sh | sudo bash` },
    ],
    note: 'Checks the machine and your DNS, sets up Caddy for HTTPS, verifies the release against its checksums, and waits for a yes before changing anything.',
  },
  {
    id: 'compose',
    label: 'Docker Compose',
    lines: [
      { text: 'mkdir gamepanel && cd gamepanel' },
      { text: 'curl -fLO https://raw.githubusercontent.com/ZsombiiHUN/gamepanel/main/compose.yml' },
      { text: 'curl -fL -o .env https://raw.githubusercontent.com/ZsombiiHUN/gamepanel/main/.env.example' },
      { text: '# set GAMEPANEL_DOMAIN in .env, then', comment: true },
      { text: 'docker compose up -d' },
      { text: 'docker compose exec panel panel create-admin you@example.com' },
    ],
    note: 'The panel and Caddy in containers. Add a node on the same machine with docker compose --profile node up -d.',
  },
  {
    id: 'local',
    label: 'Try it locally',
    lines: [
      { text: '# no Docker needed; the fake runtime pretends to run servers', comment: true },
      { text: 'make web build' },
      { text: 'GAMEPANEL_DB=./panel.db bin/panel create-admin you@example.com' },
      { text: 'GAMEPANEL_DB=./panel.db bin/panel' },
      { text: 'GAMEPANEL_NODE_TOKEN=<token> GAMEPANEL_RUNTIME=fake bin/daemon' },
    ],
    note: 'From a clone of the repository. The panel answers on http://127.0.0.1:8080; take the node token from Nodes, Create node.',
  },
]
const installId = ref('installer')
const install = computed(() => installs.find((i) => i.id === installId.value)!)
const installDir = ref(1)

const copied = ref(false)
const flash = ref<HTMLElement>()
let copiedTimer: ReturnType<typeof setTimeout> | undefined
function pickInstall(id: string) {
  if (id === installId.value) return
  installDir.value = direction(installs, installId.value, id)
  installId.value = id
  copied.value = false
}
async function copy() {
  const text = install.value.lines.filter((l) => !l.comment).map((l) => l.text).join('\n')
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    return
  }
  copied.value = true
  if (flash.value) animate(flash.value, { opacity: [0, 1, 0] }, { duration: 0.7, times: [0, 0.12, 1], ease: 'easeOut' })
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => (copied.value = false), 1600)
}

/* ---------- motion ----------
   Only things the visitor does move, and only to show what changed: the tab
   marker slides to the tab they picked, the old content leaves away from it and
   the new one arrives from its side. Exits are quicker than entrances. With
   reduced motion on, MotionConfig turns the movement into plain fades. */

// Which way the picked tab lies: 1 to the right, -1 to the left. With reduced
// motion it is 0, so the content does not travel at all and only fades.
function direction(list: { id: string }[], from: string, to: string) {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return 0
  return Math.sign(list.findIndex((x) => x.id === to) - list.findIndex((x) => x.id === from))
}

const ease = [0.22, 1, 0.36, 1] as const
const glide = { type: 'spring', bounce: 0, visualDuration: 0.28 } as const

const swap = {
  enter: (d: number) => ({ opacity: 0, x: 18 * d, filter: 'blur(2px)' }),
  center: { opacity: 1, x: 0, filter: 'blur(0px)', transition: { duration: 0.22, ease } },
  exit: (d: number) => ({ opacity: 0, x: -12 * d, filter: 'blur(2px)', transition: { duration: 0.14, ease: 'easeIn' } }),
}

// The new screenshot fades in over the old one, which stays put until it is
// covered: two half-transparent screenshots would dim the frame mid-change.
const scene = {
  enter: (d: number) => ({ opacity: 0, scale: 0.985, x: 14 * d, zIndex: 1 }),
  center: { opacity: 1, scale: 1, x: 0, zIndex: 1, transition: { duration: 0.3, ease } },
  exit: { opacity: 0, zIndex: 0, transition: { delay: 0.26, duration: 0.01 } },
}

// The install box eases to the height of the new commands, so what sits under
// it does not jump.
const swapInner = ref<HTMLElement>()
const swapHeight = ref<number>()
let ro: ResizeObserver | undefined
onMounted(() => {
  if (swapInner.value) {
    ro = new ResizeObserver(([e]) => (swapHeight.value = e.borderBoxSize?.[0]?.blockSize ?? e.target.getBoundingClientRect().height))
    ro.observe(swapInner.value)
  }
  // Fetch the other screenshots once the page is idle, so a tab never shows a
  // blank frame while its image loads.
  const preload = () => shots.forEach((s) => (new Image().src = withBase(`/screenshots/${s.id}-dark.webp`)))
  if ('requestIdleCallback' in window) requestIdleCallback(preload, { timeout: 3000 })
  else setTimeout(preload, 1500)
})
onBeforeUnmount(() => {
  ro?.disconnect()
  clearTimeout(copiedTimer)
})

/* ---------- documentation index ---------- */

type Entry = { text: string; link: string; note: string }
const sections: { title: string; who: string; items: Entry[] }[] = [
  {
    title: 'Run it',
    who: 'For whoever owns the machines',
    items: [
      { text: 'Installing the panel', link: '/panel/installing', note: 'systemd, a service user, the first admin' },
      { text: 'Reverse proxy and HTTPS', link: '/panel/reverse-proxy', note: 'Caddy, nginx, Cloudflare' },
      { text: 'Installing a node', link: '/nodes/installing', note: 'Docker, the daemon, the firewall' },
      { text: 'Backing up the panel', link: '/panel/backing-up', note: 'the database and its key file' },
      { text: 'Monitoring', link: '/panel/monitoring', note: '/healthz, /readyz and /metrics' },
    ],
  },
  {
    title: 'Administer',
    who: 'For panel admins',
    items: [
      { text: 'Eggs', link: '/admin/eggs', note: 'what imports from Pterodactyl and what does not' },
      { text: 'Creating servers', link: '/server-creation', note: 'by hand, by API, from a shop' },
      { text: 'Accounts and sign-up', link: '/admin/accounts', note: 'invites, roles, lockouts' },
      { text: 'Database hosts', link: '/admin/database-hosts', note: 'MySQL for game servers' },
      { text: 'Audit log', link: '/admin/audit-log', note: 'every event name' },
    ],
  },
  {
    title: 'Use a server',
    who: 'For server owners and their friends',
    items: [
      { text: 'Console and power', link: '/servers/console-and-power', note: 'start, stop, limits' },
      { text: 'Files', link: '/servers/files', note: 'editor, uploads, SFTP' },
      { text: 'Mods and plugins', link: '/servers/mods', note: 'install from Modrinth' },
      { text: 'Backups', link: '/servers/backups', note: 'make, restore, download' },
      { text: 'Sharing access', link: '/servers/subusers', note: 'subusers and permissions' },
    ],
  },
  {
    title: 'Build on it',
    who: 'For developers',
    items: [
      { text: 'API overview', link: '/api/overview', note: 'keys, OpenAPI 3.1, errors' },
      { text: 'Shops and billing', link: '/server-creation#selling-servers-the-shop-api', note: 'create servers on payment' },
      { text: 'Webhooks', link: '/server-creation#webhooks', note: 'signed events, retries' },
      { text: 'Pterodactyl API', link: '/api/pterodactyl', note: 'for bots, apps and billing modules' },
      { text: 'Development', link: '/reference/development', note: 'build, run, test' },
    ],
  },
]

/* ---------- comparison (guides/compare.md, "Side by side") ---------- */

const compare = [
  { k: 'Status', gp: 'Pre-alpha', pt: 'Stable', pe: '1.0 release candidate', pu: 'Stable' },
  { k: 'To run the panel you install', gp: 'One binary, or one container', pt: 'PHP 8.2+, PHP-FPM, a web server, MySQL or MariaDB, Redis, Composer, a queue worker, cron', pe: 'PHP 8.4+, PHP-FPM, a web server, a queue worker', pu: 'One package, or one container' },
  { k: 'Panel database', gp: 'SQLite', pt: 'MySQL, MariaDB', pe: 'SQLite, MySQL, MariaDB, PostgreSQL', pu: 'SQLite, MySQL, MariaDB, PostgreSQL, SQL Server' },
  { k: 'Inbound ports on a node', gp: 'SFTP and game ports only', pt: 'Wings API (8080), SFTP, game ports', pe: 'Wings API, SFTP, game ports', pu: 'Node web port, SFTP, game ports' },
  { k: 'Server recipes', gp: 'Pterodactyl eggs', pt: 'Eggs', pe: 'Eggs', pu: 'PufferPanel templates' },
  { k: 'Two-factor', gp: 'Authenticator app, passkeys', pt: 'Authenticator app', pe: 'Authenticator app, passkeys', pu: 'Authenticator app' },
  { k: 'Transfer servers between nodes', gp: 'No', pt: 'Yes', pe: 'Yes', pu: 'Not documented' },
  { k: 'Licence', gp: 'AGPL-3.0', pt: 'MIT', pe: 'AGPL-3.0', pu: 'Apache-2.0' },
]

/* ---------- releases (CHANGELOG.md) ---------- */

const releases = [
  { tag: 'v0.3.0', date: '28 Nov 2026', text: '/healthz, /readyz and Prometheus /metrics. Game servers can no longer reach each other, the node’s own services, cloud metadata or private networks. Nodes show their daemon version.' },
  { tag: 'v0.2.1', date: '26 Nov 2026', text: 'The installer becomes a guided wizard, and run again it offers upgrade, repair, change settings, add a node and uninstall.' },
  { tag: 'v0.2.0', date: '26 Nov 2026', text: 'panel import-pterodactyl moves a whole Pterodactyl panel, and adopt-wings takes over its server folders. Eggs’ config files are applied before each start.' },
  { tag: 'v0.1.1', date: '24 Nov 2026', text: 'Releases are signed with Sigstore and carry build provenance. Images are pinned by digest.' },
  { tag: 'v0.1.0', date: '24 Nov 2026', text: 'The first release.' },
]
const latest = releases[0]

/* ---------- production checklist ---------- */

const checklist = [
  { title: 'HTTPS in front of the panel.', text: 'It speaks plain HTTP; put Caddy or nginx in front.' },
  { title: 'Nodes connect with wss://.', text: 'Or the node token travels in the clear.' },
  { title: 'Admins use two factors.', text: 'GAMEPANEL_REQUIRE_MFA=admins. It is off by default.' },
  { title: 'Sign-up stays on invite.', text: 'Unless you want anyone to make an account.' },
  { title: 'Panel backups run,', text: 'and you have restored one. The database and its key file.' },
  { title: 'You know how to upgrade', text: 'and how to go back.' },
]

/* ---------- help and footer ---------- */

const help = [
  { title: 'Troubleshooting', note: 'by symptom', link: withBase('/troubleshooting') },
  { title: 'Limits and timeouts', note: 'every fixed number', link: withBase('/reference/limits') },
  { title: 'Security model', note: 'what is trusted, and why', link: withBase('/security/model') },
  { title: 'Ask in Discussions', note: 'or open an issue', link: `${GH}/discussions` },
]

const sitemap: { title: string; items: [string, string][] }[] = [
  { title: 'Getting started', items: [['Introduction', '/getting-started/introduction'], ['How it works', '/getting-started/architecture'], ['Requirements', '/getting-started/requirements'], ['Try it locally', '/getting-started/quick-start'], ['Production checklist', '/getting-started/production-checklist']] },
  { title: 'Panel', items: [['Installing', '/panel/installing'], ['Docker Compose', '/panel/docker'], ['Configuration', '/panel/configuration'], ['Single sign-on', '/panel/sso'], ['Upgrading', '/panel/upgrading']] },
  { title: 'Nodes', items: [['Installing a node', '/nodes/installing'], ['SFTP', '/nodes/sftp'], ['Network limits', '/nodes/network-limits'], ['Server isolation', '/nodes/isolation'], ['Data directory', '/nodes/data-directory']] },
  { title: 'Administration', items: [['Nodes and capacity', '/admin/nodes'], ['Eggs', '/admin/eggs'], ['Minecraft eggs', '/admin/minecraft-eggs'], ['Suspension', '/admin/suspension'], ['Audit log', '/admin/audit-log']] },
  { title: 'Using servers', items: [['Console and power', '/servers/console-and-power'], ['Startup settings', '/servers/startup'], ['Ports', '/servers/network'], ['Schedules', '/servers/schedules'], ['Activity', '/servers/activity']] },
  { title: 'API and guides', items: [['API overview', '/api/overview'], ['API reference', '/api/reference'], ['Pterodactyl API', '/api/pterodactyl'], ['Compared with other panels', '/guides/compare'], ['Coming from Pterodactyl', '/guides/from-pterodactyl']] },
]
</script>

<template>
  <MotionConfig reduced-motion="user">
  <div class="gp-home">
    <!-- The dark band: always dark, like the panel itself. -->
    <div class="band gp-band">
      <div class="release">
        <div class="wrap">
          <span class="mono">{{ latest.tag }}</span>
          <span class="muted">{{ latest.date }}: health checks, Prometheus metrics, and game servers walled off from each other and the node.</span>
          <a :href="`${GH}/blob/main/CHANGELOG.md`">Read the changelog</a>
        </div>
      </div>

      <div class="wrap hero">
        <h1>Run game servers on machines you own.</h1>
        <p class="lede">
          GamePanel is a self-hosted game server panel. The panel is one Go binary and one SQLite file. Each machine
          runs a small daemon that dials out to the panel, so nodes need no open control port. It imports Pterodactyl
          eggs as they are.
        </p>
        <p class="status">
          <span class="dot" aria-hidden="true" />
          <span>
            <strong>Pre-alpha.</strong> It works end to end and is well tested, but it has not run in production yet.
            <a :href="withBase('/getting-started/production-checklist')">Read the production checklist</a> first.
          </span>
        </p>

        <div class="start">
          <div class="install">
            <div class="install-bar">
              <div class="tabs" role="group" aria-label="How to install">
                <button
                  v-for="i in installs"
                  :key="i.id"
                  type="button"
                  :class="{ on: i.id === installId }"
                  :aria-pressed="i.id === installId"
                  @click="pickInstall(i.id)"
                >
                  {{ i.label }}
                  <motion.span v-if="i.id === installId" layout-id="install-ink" class="ink" :transition="glide" />
                </button>
              </div>
              <button type="button" class="copy" :class="{ done: copied }" aria-label="Copy the commands" @click="copy">
                <span class="icon" aria-hidden="true">
                  <AnimatePresence :initial="false">
                    <motion.svg
                      v-if="!copied"
                      key="copy"
                      width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"
                      :initial="{ opacity: 0, scale: 0.6 }"
                      :animate="{ opacity: 1, scale: 1 }"
                      :exit="{ opacity: 0, scale: 0.6 }"
                      :transition="{ duration: 0.12 }"
                    ><rect x="9" y="9" width="12" height="12" rx="2" /><path d="M5 15V5a2 2 0 0 1 2-2h10" /></motion.svg>
                    <motion.svg
                      v-else
                      key="done"
                      width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"
                      :initial="{ opacity: 0, scale: 0.6 }"
                      :animate="{ opacity: 1, scale: 1 }"
                      :exit="{ opacity: 0, scale: 0.6 }"
                      :transition="{ duration: 0.12 }"
                    ><motion.path d="M20 6 9 17l-5-5" :initial="{ pathLength: 0 }" :animate="{ pathLength: 1 }" :transition="{ duration: 0.26, ease: 'easeOut', delay: 0.04 }" /></motion.svg>
                  </AnimatePresence>
                </span>
                <span class="label" aria-hidden="true"><span class="a">Copy</span><span class="b">Copied</span></span>
                <span class="sr" aria-live="polite">{{ copied ? 'Copied' : '' }}</span>
              </button>
            </div>
            <motion.div class="swap" :initial="false" :animate="swapHeight === undefined ? {} : { height: swapHeight }" :transition="glide">
              <div ref="swapInner" class="swap-inner">
                <AnimatePresence mode="popLayout" :initial="false" :custom="installDir">
                  <motion.div :key="installId" class="swap-item" :custom="installDir" initial="enter" animate="center" exit="exit" :variants="swap">
                    <div class="code">
                      <pre><code><span v-for="(l, n) in install.lines" :key="n" :class="{ c: l.comment }">{{ l.text }}
</span></code></pre>
                      <span ref="flash" class="flash" aria-hidden="true" />
                    </div>
                    <p class="install-note">{{ install.note }}</p>
                  </motion.div>
                </AnimatePresence>
              </div>
            </motion.div>
          </div>

          <nav class="side" aria-label="Where to start">
            <a :href="withBase('/panel/installing')">
              <span><span class="name">Install guide</span><span class="note">systemd, a service user, the first admin</span></span>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14" /><path d="m13 6 6 6-6 6" /></svg>
            </a>
            <a :href="withBase('/guides/from-pterodactyl')">
              <span><span class="name">Coming from Pterodactyl</span><span class="note">import the panel, adopt Wings’ server folders</span></span>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14" /><path d="m13 6 6 6-6 6" /></svg>
            </a>
            <a :href="withBase('/getting-started/architecture')">
              <span><span class="name">How it works</span><span class="note">panel, nodes, one container per server</span></span>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14" /><path d="m13 6 6 6-6 6" /></svg>
            </a>
          </nav>
        </div>

        <div class="product">
          <div class="shot-tabs" role="group" aria-label="Screens of the panel">
            <button
              v-for="s in shots"
              :key="s.id"
              type="button"
              :class="{ on: s.id === shotId }"
              :aria-pressed="s.id === shotId"
              @click="pickShot(s.id)"
            >
              <motion.span v-if="s.id === shotId" layout-id="shot-pill" class="pill" :transition="glide" />
              <span class="t">{{ s.label }}</span>
            </button>
          </div>
          <figure>
            <div class="frame">
              <AnimatePresence :initial="false" :custom="shotDir">
                <motion.img
                  :key="shot.id"
                  :src="withBase(`/screenshots/${shot.id}-dark.webp`)"
                  :alt="shot.alt"
                  width="1440"
                  height="900"
                  decoding="async"
                  :custom="shotDir"
                  initial="enter"
                  animate="center"
                  exit="exit"
                  :variants="scene"
                />
              </AnimatePresence>
            </div>
            <motion.figcaption
              :key="shot.id"
              :initial="shotTouched ? { opacity: 0 } : false"
              :animate="{ opacity: 1 }"
              :transition="{ duration: 0.2, delay: 0.06 }"
            >{{ shot.caption }}</motion.figcaption>
          </figure>
        </div>
      </div>
    </div>

    <main class="body">
      <section class="wrap" aria-labelledby="h-docs">
        <div class="head">
          <h2 id="h-docs">Documentation</h2>
          <a :href="withBase('/getting-started/introduction')">Start with the introduction</a>
        </div>
        <div class="cols">
          <nav v-for="s in sections" :key="s.title" :aria-label="s.title">
            <h3>{{ s.title }}</h3>
            <p class="who">{{ s.who }}</p>
            <ul>
              <li v-for="i in s.items" :key="i.link">
                <a :href="withBase(i.link)">
                  <span class="name">{{ i.text }}</span>
                  <span class="note">{{ i.note }}</span>
                </a>
              </li>
            </ul>
          </nav>
        </div>
      </section>

      <section class="wrap" aria-labelledby="h-compare">
        <div class="compare-head">
          <div>
            <h2 id="h-compare">How it compares</h2>
            <p>
              Against the panels people usually come from. GamePanel is the small one: no PHP, no Redis, no queue
              worker, and nodes that never open a control port. It is also the young one.
            </p>
          </div>
          <div class="links">
            <a :href="withBase('/guides/compare')">Full comparison</a>
            <a :href="withBase('/guides/compare#where-gamepanel-is-behind')">Where GamePanel is behind</a>
          </div>
        </div>
        <div class="table">
          <table>
            <thead>
              <tr>
                <th scope="col"><span class="sr">Feature</span></th>
                <th scope="col" class="us">GamePanel</th>
                <th scope="col">Pterodactyl 1.x</th>
                <th scope="col">Pelican</th>
                <th scope="col">PufferPanel 3</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in compare" :key="r.k">
                <th scope="row">{{ r.k }}</th>
                <td class="us">{{ r.gp }}</td>
                <td>{{ r.pt }}</td>
                <td>{{ r.pe }}</td>
                <td>{{ r.pu }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="checked">
          Checked on 25 November 2026 against Pterodactyl Panel 1.15.2 with Wings 1.13.5, Pelican 1.0.0-rc.4 and
          PufferPanel 3.0.9.
        </p>
      </section>

      <div class="wrap pair">
        <section class="releases" aria-labelledby="h-rel">
          <div class="head">
            <h2 id="h-rel">Releases</h2>
            <a :href="`${GH}/releases`">All releases on GitHub</a>
          </div>
          <ol>
            <li v-for="v in releases" :key="v.tag">
              <div class="tag">
                <a class="mono" :href="`${GH}/releases/tag/${v.tag}`">{{ v.tag }}</a>
                <div class="date">{{ v.date }}</div>
              </div>
              <p>{{ v.text }}</p>
            </li>
          </ol>
          <p class="after">
            Upgrade the panel and every node to the same version together. Before 1.0, a minor version can need a
            step from you: <a :href="withBase('/panel/upgrading')">Upgrading</a>.
          </p>
        </section>

        <section class="checklist" aria-labelledby="h-prod">
          <div class="head">
            <h2 id="h-prod">Before you open it to users</h2>
          </div>
          <ul>
            <li v-for="c in checklist" :key="c.title">
              <span class="box" aria-hidden="true" />
              <span><strong>{{ c.title }}</strong> <span class="muted">{{ c.text }}</span></span>
            </li>
          </ul>
          <a class="all" :href="withBase('/getting-started/production-checklist')">The whole production checklist</a>
        </section>
      </div>

      <section class="wrap help" aria-labelledby="h-help">
        <h2 id="h-help">When something goes wrong</h2>
        <div class="help-grid">
          <a v-for="h in help" :key="h.title" :href="h.link">
            <span class="name">{{ h.title }}</span>
            <span class="note">{{ h.note }}</span>
          </a>
        </div>
      </section>
    </main>

    <footer class="foot">
      <div class="wrap">
        <div class="sitemap">
          <nav v-for="col in sitemap" :key="col.title" :aria-label="col.title">
            <h3>{{ col.title }}</h3>
            <ul>
              <li v-for="[text, link] in col.items" :key="link">
                <a :href="withBase(link)">{{ text }}</a>
              </li>
            </ul>
          </nav>
        </div>
        <div class="legal">
          <span>GamePanel. Released under the AGPL-3.0 license.</span>
          <div class="legal-links">
            <a :href="GH">GitHub</a>
            <a :href="`${GH}/discussions`">Discussions</a>
            <a :href="withBase('/llms.txt')">llms.txt</a>
            <a :href="`${GH}/edit/main/docs/index.md`">Edit this page on GitHub</a>
          </div>
        </div>
      </div>
    </footer>
  </div>
  </MotionConfig>
</template>

<style scoped>
.gp-home {
  /* How far the screenshot hangs down into the light body. */
  --overlap: clamp(72px, 17vw, 260px);
  color: var(--gp-text);
  font-size: 16px;
  line-height: 1.55;
}

.wrap {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 24px;
}

.mono {
  font-family: var(--vp-font-family-mono);
}

.muted {
  color: var(--gp-muted);
}

a {
  color: var(--gp-text);
  text-decoration: underline;
  text-underline-offset: 3px;
  text-decoration-thickness: 1px;
  transition: color 0.15s;
}

a:hover {
  color: var(--gp-muted);
}

h1,
h2,
h3 {
  margin: 0;
  border: 0;
  padding: 0;
  color: var(--gp-text);
}

ul,
ol {
  list-style: none;
  margin: 0;
  padding: 0;
}

button {
  font: inherit;
  cursor: pointer;
  transition:
    color 0.15s,
    background-color 0.15s,
    transform 0.1s;
}

/* A press registers at once, before anything else happens. */
button:active {
  transform: scale(0.97);
}

.sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}

/* ---------- band ---------- */

.band {
  /* Its own formatting context, so the screenshot's negative margin shortens
     the band instead of collapsing out of it. */
  display: flow-root;
  background: var(--gp-panel);
  color: var(--gp-text);
}

:global(.dark) .band {
  background: var(--gp-side);
  border-bottom: 1px solid var(--gp-line);
}

.release {
  border-bottom: 1px solid var(--gp-line);
  font-size: 14px;
}

.release .wrap {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 6px 12px;
  padding-top: 10px;
  padding-bottom: 10px;
  text-align: center;
}

.release .mono {
  font-size: 13px;
}

.release a {
  font-weight: 500;
}

.hero {
  padding-top: 80px;
}

h1 {
  max-width: 15ch;
  font-size: clamp(40px, 6vw, 68px);
  line-height: 1.02;
  font-weight: 600;
  letter-spacing: -0.035em;
  text-wrap: balance;
}

.lede {
  margin: 24px 0 0;
  max-width: 620px;
  font-size: 19px;
  line-height: 1.55;
  color: var(--gp-muted);
  text-wrap: pretty;
}

.status {
  margin: 18px 0 0;
  max-width: 620px;
  display: flex;
  gap: 10px;
  align-items: baseline;
  font-size: 14px;
  color: var(--gp-faint);
}

.status .dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--gp-warn);
  transform: translateY(-1px);
}

.status strong {
  color: var(--gp-text);
  font-weight: 500;
}

/* install */

.start {
  margin-top: 40px;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 24px 40px;
}

.install {
  flex: 1 1 560px;
  max-width: 760px;
  min-width: 0;
  border: 1px solid var(--gp-line-strong);
  border-radius: 12px;
  background: var(--gp-chip);
  overflow: hidden;
}

.install-bar {
  display: flex;
  align-items: stretch;
  justify-content: space-between;
  border-bottom: 1px solid var(--gp-line-strong);
  padding: 0 6px 0 8px;
}

.tabs {
  display: flex;
  flex-wrap: wrap;
}

.tabs button {
  position: relative;
  height: 46px;
  padding: 0 12px;
  border: 0;
  margin-bottom: -1px;
  background: transparent;
  font-size: 14px;
  color: var(--gp-faint);
}

.tabs button:hover {
  color: var(--gp-text);
}

.tabs button.on {
  color: var(--gp-text);
}

/* The underline is one element that slides from tab to tab. */
.ink {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 2px;
  border-radius: 2px;
  background: var(--gp-text);
}

.copy {
  align-self: center;
  display: flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 10px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--gp-muted);
  font-size: 13px;
}

.copy:hover {
  background: var(--gp-line);
  color: var(--gp-text);
}

.copy.done,
.copy.done:hover {
  color: var(--gp-good);
}

.copy .icon {
  display: grid;
  width: 14px;
  height: 14px;
}

.copy .icon > * {
  grid-area: 1 / 1;
}

/* Both words sit in one cell, so the button keeps its width when it changes. */
.copy .label {
  display: grid;
  justify-items: start;
}

.copy .label > span {
  grid-area: 1 / 1;
  transition:
    opacity 0.15s,
    transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);
}

.copy .label .b,
.copy.done .label .a {
  opacity: 0;
  transform: translateY(5px);
}

.copy.done .label .a {
  transform: translateY(-5px);
}

.copy.done .label .b {
  opacity: 1;
  transform: none;
}

.swap {
  overflow: hidden;
}

.swap-inner {
  position: relative;
}

.code {
  position: relative;
}

/* Lights up the commands for a moment when they are copied. */
.flash {
  position: absolute;
  inset: 0;
  opacity: 0;
  pointer-events: none;
  background: color-mix(in srgb, var(--gp-good) 12%, transparent);
}

.install pre {
  margin: 0;
  padding: 18px 20px 20px;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 13.5px;
  line-height: 1.75;
  color: var(--gp-text);
}

.install pre code {
  font: inherit;
  background: none;
  padding: 0;
}

.install pre .c {
  color: var(--gp-faint);
}

.install-note {
  margin: 0;
  border-top: 1px solid var(--gp-line-strong);
  padding: 12px 20px;
  font-size: 13.5px;
  color: var(--gp-faint);
}

.side {
  flex: 1 1 280px;
  max-width: 360px;
  display: flex;
  flex-direction: column;
  padding-top: 6px;
}

.side a {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 48px;
  padding: 8px 0;
  border-bottom: 1px solid var(--gp-line);
  text-decoration: none;
}

.side a:first-child {
  padding-top: 0;
}

.side svg {
  flex: none;
  color: var(--gp-faint);
  transition: transform 0.15s;
}

.side a:hover svg {
  transform: translateX(2px);
  color: var(--gp-text);
}

.name {
  display: block;
  font-weight: 500;
}

.note {
  display: block;
  font-size: 14px;
  color: var(--gp-faint);
}

/* screenshots */

.product {
  position: relative;
  z-index: 1;
  margin-top: 72px;
  margin-bottom: calc(-1 * var(--overlap));
}

.shot-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-bottom: 14px;
}

.shot-tabs button {
  position: relative;
  height: 36px;
  padding: 0 14px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: transparent;
  font-size: 14px;
  color: var(--gp-faint);
}

.shot-tabs button:hover {
  color: var(--gp-text);
}

.shot-tabs button.on {
  color: var(--gp-text);
}

/* One pill that slides to the picked screen. */
.pill {
  position: absolute;
  inset: -1px;
  border: 1px solid var(--gp-line-strong);
  border-radius: 8px;
  background: var(--gp-chip);
}

.shot-tabs .t {
  position: relative;
}

figure {
  margin: 0;
}

.frame {
  display: grid;
  border: 1px solid var(--gp-line-strong);
  border-radius: 14px;
  overflow: hidden;
  background: var(--gp-well);
  box-shadow:
    0 30px 80px -20px rgb(0 0 0 / 0.55),
    0 12px 24px -12px rgb(0 0 0 / 0.35);
}

.frame img {
  grid-area: 1 / 1;
  display: block;
  width: 100%;
  height: auto;
  aspect-ratio: 16 / 10;
}

/* The caption sits below the band, on the page's own colours. */
figcaption {
  margin-top: 14px;
  font-size: 14px;
  color: #65635d;
}

:global(.dark) figcaption {
  color: #8e8c86;
}

/* ---------- body ---------- */

.body {
  padding-top: var(--overlap);
}

.body > section,
.body > .pair {
  padding-top: 112px;
}

.body > section:first-child {
  padding-top: 96px;
}

.head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px 24px;
  border-bottom: 1px solid var(--gp-text);
  padding-bottom: 14px;
  font-size: 15px;
}

h2 {
  font-size: 28px;
  line-height: 1.25;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.cols {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(250px, 100%), 1fr));
  gap: 40px 32px;
  padding-top: 28px;
}

.cols h3 {
  font-size: 17px;
  font-weight: 600;
}

.who {
  margin: 2px 0 12px;
  font-size: 14px;
  color: var(--gp-faint);
}

.cols li {
  border-top: 1px solid var(--gp-line);
}

.cols a {
  display: block;
  padding: 10px 0;
  text-decoration: none;
}

.cols .name {
  font-size: 15px;
}

.cols .note {
  font-size: 13.5px;
}

/* comparison */

.compare-head {
  display: flex;
  flex-wrap: wrap;
  gap: 24px 64px;
  align-items: flex-end;
  justify-content: space-between;
}

.compare-head > div:first-child {
  max-width: 640px;
}

.compare-head p {
  margin: 10px 0 0;
  color: var(--gp-muted);
  text-wrap: pretty;
}

.links {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 20px;
  font-size: 15px;
}

.table {
  margin-top: 28px;
  overflow-x: auto;
  border: 1px solid var(--gp-line);
  border-radius: 12px;
}

table {
  display: table;
  width: 100%;
  min-width: 820px;
  margin: 0;
  border-collapse: collapse;
  font-size: 14.5px;
}

tr {
  background: transparent !important;
  border: 0;
  vertical-align: top;
}

th,
td {
  padding: 13px 18px;
  border: 0;
  border-top: 1px solid var(--gp-line);
  text-align: left;
}

thead th {
  padding-top: 14px;
  padding-bottom: 14px;
  border-top: 0;
  font-weight: 600;
  width: 19.5%;
}

thead th:first-child {
  width: 22%;
}

tbody th {
  font-weight: 500;
  color: var(--gp-muted);
}

td {
  color: var(--gp-muted);
}

.us {
  background: var(--gp-side);
  color: var(--gp-text);
  font-weight: 500;
}

thead .us {
  font-weight: 600;
}

.checked {
  margin: 12px 0 0;
  font-size: 13px;
  color: var(--gp-faint);
}

/* releases and checklist */

.pair {
  display: flex;
  flex-wrap: wrap;
  gap: 64px 72px;
}

.releases {
  flex: 999 1 520px;
  min-width: 0;
}

.checklist {
  flex: 1 1 340px;
  min-width: 0;
}

.releases li {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 24px;
  padding: 18px 0;
  border-bottom: 1px solid var(--gp-line);
}

.tag {
  flex: 0 0 150px;
}

.tag a {
  font-size: 15px;
  font-weight: 500;
  text-decoration: none;
}

.date {
  font-size: 13px;
  color: var(--gp-faint);
}

.releases li p {
  flex: 1 1 320px;
  margin: 0;
  font-size: 15px;
  color: var(--gp-muted);
  text-wrap: pretty;
}

.after {
  margin: 16px 0 0;
  font-size: 14px;
  color: var(--gp-muted);
}

.checklist li {
  display: flex;
  gap: 12px;
  padding: 13px 0;
  border-bottom: 1px solid var(--gp-line);
  font-size: 15px;
}

.checklist strong {
  font-weight: 500;
}

.box {
  flex: none;
  width: 16px;
  height: 16px;
  margin-top: 3px;
  border: 1.5px solid var(--gp-line-strong);
  border-radius: 4px;
}

.all {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  margin-top: 8px;
  font-size: 15px;
  font-weight: 500;
}

/* help */

.help h2 {
  margin-bottom: 18px;
  font-size: 20px;
  letter-spacing: -0.01em;
}

.help-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
  border-top: 1px solid var(--gp-line);
  border-left: 1px solid var(--gp-line);
}

.help-grid a {
  display: block;
  padding: 20px 22px 22px;
  border-right: 1px solid var(--gp-line);
  border-bottom: 1px solid var(--gp-line);
  text-decoration: none;
}

.help-grid a:hover {
  background: var(--gp-side);
  color: var(--gp-text);
}

.help-grid .note {
  margin-top: 2px;
}

/* ---------- footer ---------- */

.foot {
  margin-top: 128px;
  background: var(--gp-side);
  border-top: 1px solid var(--gp-line);
}

.foot .wrap {
  padding-top: 56px;
  padding-bottom: 32px;
}

.sitemap {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(150px, 100%), 1fr));
  gap: 36px 28px;
}

.sitemap h3 {
  margin-bottom: 10px;
  font-size: 14px;
  font-weight: 600;
}

.sitemap ul {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.sitemap a,
.legal a {
  font-size: 14px;
  color: var(--gp-muted);
  text-decoration: none;
}

.sitemap a:hover,
.legal a:hover {
  color: var(--gp-text);
}

.legal {
  margin-top: 48px;
  padding-top: 20px;
  border-top: 1px solid var(--gp-line-strong);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px 24px;
  font-size: 13.5px;
  color: var(--gp-muted);
}

.legal-links {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 20px;
}

@media (prefers-reduced-motion: reduce) {
  button,
  .copy .label > span {
    transition: none;
  }

  button:active {
    transform: none;
  }
}

@media (max-width: 640px) {
  .hero {
    padding-top: 48px;
  }

  .lede {
    font-size: 17px;
  }

  .body > section,
  .body > .pair {
    padding-top: 80px;
  }

  .body > section:first-child {
    padding-top: 64px;
  }

  .foot {
    margin-top: 96px;
  }
}
</style>
