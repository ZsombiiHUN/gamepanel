# Changelog

All notable changes to GamePanel are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). Before 1.0, a minor version
(0.**x**.0) may change the API or need you to do something on upgrade; such
changes are listed under **Upgrade notes**.

Upgrade the panel and every node to the same version together. See
[Upgrading](docs/panel/upgrading.md).

## [Unreleased]

### Changed

- Game servers run with a read-only root filesystem and a `/tmp` held in
  memory (100 MB, `GAMEPANEL_TMP_MB`), as Pterodactyl's Wings runs them.
  Before, a server could write anywhere in its container: those files landed
  in Docker's own storage, outside its disk limit, so one server could fill
  the node through `/tmp`. `/tmp` counts against the server's memory limit.
  The server's own folder is unchanged. Each server's container is rebuilt
  the next time it starts. A `VOLUME` the game's image declares is held in
  memory the same way, instead of becoming an unbounded Docker volume.

### Upgrade notes

- When a server's container is rebuilt at its next start, anything its game
  wrote outside `/home/container` (in the container itself) is gone, and
  `/tmp` is emptied at every start from then on. Eggs that keep state
  elsewhere must keep it under `/home/container`. Backups never held it.

## [0.4.2] - 2026-12-05

A patch release for panels and nodes under load. Upgrade the panel and every
node with `install.sh upgrade`.

### Fixed

- Many sign-ins, sign-ups or password changes at the same moment no longer
  use up the panel machine's memory. Each password hash takes 64 MiB, and
  nothing limited how many ran at once: 20 at the same time took the panel
  past 2 GB, and 50 to 5 GB, which it kept afterwards. Now one hash runs per
  4 CPU cores (1 to 4), the rest wait their turn, and the memory is handed
  back once they are done. The same 50 now peak at about 160 MiB and finish
  three times sooner. A request that waits more than 15 seconds gets `503`
  with `Retry-After`; it does not count as a wrong password.
- Saving a new password no longer holds up the panel's other database
  writes while it is hashed.
- Accounts made without a password (single sign-on, or by the API without
  one) no longer spend a password hash on a random one.
- A node comes back online within a second of a reboot, however many servers
  it has. The daemon used to start every server that had been running, one at
  a time, before it connected to the panel: with 96 servers the node showed
  offline, and every server unknown, for close to a minute, and nobody could
  act on any of them. It now connects first and starts them 4 at a time in
  the background (96 servers in about 17 seconds); the ones still waiting
  show as starting. A server someone stops or acts on before its turn is
  left as they chose.
- Servers on a node that goes offline show as unknown, not with the last
  state the node reported. A server whose node had lost its connection kept
  showing "running" (and its last CPU and memory figures) though nobody
  could tell, and the panel acted on it: a schedule set to run only while
  the server is online still ran, and the Pterodactyl-compatible API said it
  was running. Open consoles are told straight away; webhooks are not, since
  nothing happened to the server itself.
- A server name must have at least one visible character. A name made only
  of zero-width or blank-looking characters (such as `U+200B` or the Hangul
  filler `U+3164`) was accepted and showed as an empty card. Emoji joined
  with zero-width joiners still work. Existing names are not changed.
- A server that fills its disk limit is stopped within a few seconds of
  passing it, not half a minute later. Its folder was measured every 30
  seconds, so a game writing 10 MB a second reached 386 MB on a 200 MB limit
  before it was stopped. A running server is now measured every 5 seconds
  once it is near its limit: at 80% of it, growing toward it fast, or when
  the node's disk as a whole has grown by enough that it might be (a cheap
  check that catches a server filling up between two measurements). The
  same game is now stopped at 211 to 236 MB. Servers far from their limit
  are still measured every 30 seconds, so large worlds are not walked more
  often. The limit is still not a hard quota: see
  [Disk usage](docs/nodes/data-directory.md#disk-usage).

## [0.4.1] - 2026-12-05

A patch release. Upgrade the panel and every node with `install.sh upgrade`;
on a machine with both, that also repairs `/etc/gamepanel` (see below).

### Fixed

- The release binaries and Docker images show the web interface again. Every
  release from 0.1.0 to 0.4.0 served a blank page: the built JavaScript and
  CSS were never committed (an unanchored `dist/` in `.gitignore` matched
  `internal/web/dist/assets`), so the panel answered them with `index.html`.
  A test now fails when `index.html` loads a file that is not embedded, the
  release runs it, and CI fails when the committed UI does not match `web/`.
- Game servers can resolve names on nodes whose DNS server has a private or
  link-local address: Google Cloud (`169.254.169.254`), AWS (the VPC
  resolver), and home or Proxmox networks where the router answers DNS. The
  servers' firewall dropped those lookups, so installs failed with
  `Could not resolve host`, and the only way out was
  `GAMEPANEL_BLOCK_PRIVATE=0`. The daemon now lets port 53 through to the
  node's resolvers, and only those.
- A backup can be restored over the server's files when it is bigger than
  the free space. The disk limit counted the whole backup on top of the
  current usage, as if the files it overwrites took no room, so a world
  backup (most of a server's usage) could only be restored with
  **delete all current files first**. Now only what the restore adds counts,
  and when a restore really would not fit, the error suggests that option.
- The **Restore** button is disabled while the server runs, with a note to
  stop it first. The node already refused such restores; the button looked
  usable and the refusal only showed afterwards.
- `panel reset-2fa`, `reset-link`, `create-admin` and `setup-code` find the
  panel's database through `/etc/gamepanel/panel.env` when `GAMEPANEL_DB` is
  not set, so `sudo panel reset-2fa <email>` works on an installed panel.
  Before, a command run without the panel's settings created an empty
  `panel.db` in the current folder and answered "no such user". Now only
  `create-admin` may start a new database; the others say what is missing.
- Installing a node on the panel's machine no longer locks the panel's user
  out of `/etc/gamepanel`, which broke the documented way to run panel
  commands ("Permission denied" reading `panel.env`). `install.sh upgrade`
  repairs machines installed before.
- A deleted schedule shows by name in the server's activity, like a created
  one, instead of by its number ("deleted a schedule · 1").

## [0.4.0] - 2026-12-04

### Added

- First-run setup in the browser. A panel without accounts sends visitors to
  `/setup`, which asks for a one-time setup code from the panel's log (or
  `panel setup-code`), then the first admin account, the panel's name, public
  address, sign-up and two-factor policy, the bundled game templates to
  install, and the first node, whose daemon token it shows at the end. The
  choices are kept in the database; a `GAMEPANEL_*` variable that is set wins
  and shows as locked.
- `GAMEPANEL_NAME` names the panel on the sign-in page and in the sidebar.
- A short confirmation pops up in the corner after one-click actions: power
  buttons, reinstall, starting, deleting or restoring a backup, and running or
  deleting a schedule.
- The new-schedule form says in words when the cron expression runs ("Every 15
  minutes, between 09:00 and 17:59, Monday through Friday"), and warns when it
  does not parse.
- Tests that the node's connection to the panel and SFTP use hybrid
  post-quantum key exchange (X25519 + ML-KEM-768). GamePanel has used it since
  Go 1.24 and `x/crypto` added it; the tests keep it from being turned off.
  [Post-quantum encryption](docs/security/post-quantum.md) explains what is
  covered, how to get it between browsers and an nginx proxy, and what is not
  post-quantum yet (signatures).
- A website at <https://zsombiihun.github.io/gamepanel/>: what GamePanel is,
  a tour, how to migrate from Pterodactyl and how the two compare, plus a
  changelog page. The docs moved to `/gamepanel/docs/`; old addresses
  redirect.

### Changed

- `install.sh` no longer asks for the admin's email: it prints a setup code and
  the rest is chosen in the browser. `--email` still makes the admin from the
  terminal (and then sets `GAMEPANEL_REQUIRE_MFA=admins` as before).
- `install.sh node` installs the network tools the daemon uses when they are
  missing (`iproute2`, `util-linux`, `iptables`, with apt or dnf) and lists
  them in its plan. Before, a minimal Debian or Ubuntu got network limits
  turned off, or stopped with "iptables is missing" when Docker was already
  installed.
- Schedules describe any cron expression in plain words, not only daily and
  hourly ones.
- Folders with more than 300 entries (world region files, big mod packs) stay
  fast: the file list renders only the rows near the screen.

### Fixed

- A server whose container was removed outside the panel (`docker rm`,
  `docker system prune`) shows as Offline instead of Unknown and is no longer
  counted under Needs attention. Starting it recreates the container; stopping
  it does nothing, as for any offline server, and a backup can be restored to
  it. Before, Start failed with "not found" unless the container had been
  marked for a rebuild. (#121)
- Renaming a server, changing its owner, external id or ports, a new database,
  and the Pterodactyl application API's update routes no longer answer with an
  empty object when reading the result back from the database fails; they
  return the error. The database list, port list and the client API's server
  details report a failed lookup instead of answering with partial data.
- The Pterodactyl import plan notes an egg whose `docker_images` cannot be
  read, instead of importing it without images silently.
- Server cards no longer cut off memory and disk use at common window widths
  ("1.8 / 2.0 GiB" names the unit once; a value that still does not fit moves
  under its label).

## [0.3.0] - 2026-11-28

### Added

- `/healthz` (the panel serves requests) and `/readyz` (and its database
  answers), for load balancers and orchestrators, and `panel healthcheck`,
  which the Docker image now uses as its `HEALTHCHECK`. Docker Compose starts
  Caddy once the panel is healthy.
- `/metrics` in Prometheus format, behind `GAMEPANEL_METRICS_TOKEN`: nodes
  (and how many are connected), servers, accounts, webhook deliveries, request
  rates and latencies by area. Not served without a token. See
  [Monitoring](docs/panel/monitoring.md).
- The Nodes page shows the version each node's daemon runs, and warns when it
  differs from the panel's.

### Changed

- Database reads use a pool of read-only connections next to the one
  connection that writes, so long lists and counts no longer queue every
  other request behind them.

### Fixed

- The API description reported version 0.1.0 whatever the panel ran.
- A slow database could stall a node's whole connection (console, replies,
  usage) while install statuses waited to be written; they now queue without
  blocking it.

### Security

- Game servers are isolated from each other and from the node. Every server
  and install container joins a `gamepanel0` network with inter-container
  traffic off, and the daemon keeps iptables chains so servers cannot reach
  the node's own services (SSH, the panel, SFTP, databases), ports that other
  containers publish on the node, cloud metadata (`169.254.0.0/16`), or
  private networks (10/8, 172.16/12, 192.168/16, 100.64/10: the node's LAN,
  a provider's private network). Servers still reach the internet, and other
  servers' published ports at the node's address (proxies). New settings:
  `GAMEPANEL_FIREWALL`, `GAMEPANEL_HOST_PORTS`, `GAMEPANEL_BLOCK_PRIVATE`,
  `GAMEPANEL_NETWORK`. See [Server isolation](docs/nodes/isolation.md).
- Game servers run as a system user of their own (`GAMEPANEL_CONTAINER_USER`;
  the installer creates `gamepanel-game`), not uid 1000, which on most
  machines is a person's login account. Existing servers' files move to it at
  their next start.
- Container logs rotate (local driver, 3 × 10 MB). Docker's default log grew
  without limit, outside the server's disk limit, so a server printing a lot
  could fill the node's disk.
- The app is served with a strict Content-Security-Policy (scripts only from
  the panel and its inline theme script by hash; no plugins, `<base>` or
  framing), plus `Cross-Origin-Opener-Policy: same-origin` and a
  `Permissions-Policy`.
- Webhooks no longer reach private, loopback or link-local addresses (cloud
  metadata, internal services): plain ones are refused when saved, and names
  that resolve inward fail at delivery. `GAMEPANEL_WEBHOOK_ALLOW_PRIVATE=1`
  allows them.
- The daemon refuses a plain `ws://` panel address unless it is on the node
  or a private network address (`GAMEPANEL_ALLOW_INSECURE_PANEL_URL=1`
  overrides).
- The panel closes idle keep-alive connections after two minutes.
- Copying a file, or compressing files, at a path under a file
  (`server.properties/x`) or under a symlink that leads out of the server's
  folder no longer makes the daemon loop forever. Each such request kept a
  CPU core busy until the daemon restarted, and any user who can write a
  server's files could send it. Such paths are now refused with a clear
  message.

### Upgrade notes

- The daemon needs `iptables` and refuses to start when it cannot set up the
  firewall. Where it cannot see Docker's network (Docker Desktop, rootless
  Docker), set `GAMEPANEL_FIREWALL=off`.
- Game servers can no longer reach private networks. A server that uses a
  database or another service on one (another machine on the LAN, a
  provider's private network) needs `GAMEPANEL_BLOCK_PRIVATE=0` on its node.
- Servers can no longer reach services on the node. A database on the node
  that servers use needs `GAMEPANEL_HOST_PORTS=3306/tcp` (its port).
- Running servers keep their old container until they next start; each is
  then rebuilt on the new network. Restart servers to isolate them sooner.
- `install.sh upgrade` creates the `gamepanel-game` user and sets
  `GAMEPANEL_CONTAINER_USER`. Manual and Docker Compose installs should set
  it themselves (docs/nodes/configuration.md).
- A node set to `ws://` with a public address or a host name stops
  connecting: use `wss://` (or `https://`).
- A webhook to a private address stops delivering until
  `GAMEPANEL_WEBHOOK_ALLOW_PRIVATE=1` is set.

## [0.2.1] - 2026-11-26

### Added

- `curl -fsSL .../install.sh | sudo bash` with no command is a guided
  install: it asks whether to install the panel, a node or both, checks the
  machine (memory, disk, ports, Docker) and whether the domain points at it,
  asks only what it needs, shows the terms (AGPL-3.0, and the Let's Encrypt
  Subscriber Agreement when Caddy gets the certificate) and the plan, and
  waits for a yes. Steps show a spinner and their result; their output goes
  to `/var/log/gamepanel-install.log` (the admin's password never does), and
  a failed step shows its last log lines. With a command, it asks only for
  options left out. A node install now waits until the panel accepts the
  token, and says so when it does not.
- Run again where GamePanel is installed, the installer shows what runs there
  and whether a newer release is out, and offers Upgrade, Repair (reinstall
  the running version; data and settings stay), Change settings (the panel's
  domain, HTTPS with Caddy, a node's token or panel), Add a node here, and
  Uninstall. The same work without questions: `install.sh repair`,
  `install.sh configure --domain|--https|--token|--panel`, and
  `install.sh uninstall [--purge] --yes`. Uninstall keeps the database, server
  files and settings unless asked (`--purge` copies the database to
  `/var/backups/gamepanel` first) and never removes Docker or Caddy. See
  [Repair, settings and uninstalling](docs/panel/managing.md).

### Changed

- The installer needs the terms accepted: on a terminal it asks; without one,
  add `--accept-terms` or `--yes`. `install.sh terms` prints them, and a dated
  copy of what was accepted is kept in `/etc/gamepanel/terms-accepted.txt`.
  Unattended installs (cloud-init, scripts) that did not pass `--yes` must add
  it.
- A node install starts Docker when it is installed but not running.

### Fixed

- Installing a node over a kept `daemon.env` ignored a new `--token` or
  `--panel`; they now replace the old values. Installing the panel over an
  existing one backs up its database first, as `upgrade` does.

## [0.2.0] - 2026-11-26

### Added

- Docs: [GamePanel compared](docs/guides/compare.md) sets GamePanel beside
  Pterodactyl, Pelican, PufferPanel, Crafty Controller and AMP, including
  where GamePanel is behind. The README opens with a 30-second demo.
- `panel import-pterodactyl` moves a Pterodactyl 1.x panel to GamePanel (#95).
  It reads Pterodactyl's database read-only (the login and `APP_KEY` can come
  from Pterodactyl's `.env`) and reports which users, nodes, eggs, servers,
  ports, subusers, schedules and databases come over, what changes and what
  is left out. With `--apply` it writes them into a new panel in one
  transaction, keeping server UUIDs and ports, passwords and (with the
  `APP_KEY`) two-factor, and prints a token for each node.
- `gamepanel-daemon adopt-wings` (or `install.sh node --adopt-wings DIR`)
  takes over the server folders Wings kept on a node: files keep their owner
  and nothing is reinstalled. Servers still running under Wings are stopped
  with their egg's stop command, so they save their world, and started again
  under GamePanel. `scripts/ptero-import-smoke.sh` runs the whole move against
  a real Pterodactyl and Wings.
- Eggs' `config.files` are applied before each start, as Pterodactyl's Wings
  does: Minecraft's `server.properties` gets the server's port, BungeeCord's
  `config.yml` its bind address, and so on, for the `properties`, `ini`,
  `yaml`, `json` and `file` parsers (#86). A missing file is created, and
  comments and key order are kept. Values come only from the server's own
  settings: unlike Wings, the node never fills a placeholder from its own
  configuration.
- Startup commands can use `{{server.build.default.port}}`,
  `{{server.build.memory}}`, `{{server.build.default.ip}}` and
  `{{server.uuid}}`; each becomes the environment variable that holds it
  (#84). Servers also get Wings' `SERVER_IP` and `P_SERVER_UUID` variables.
- Pterodactyl's application API (`/api/application`), the part WHMCS,
  Paymenter and Blesta modules use (#88): accounts, servers (create, details,
  build, startup, suspend, unsuspend, reinstall, delete), nodes and
  allocations, locations, nests and eggs, in Pterodactyl's shapes and error
  format. It takes an administrator's API key, never a browser session, and
  runs through the same code as GamePanel's own API, so the activity log and
  webhooks see it. Each server gets a numeric id that is never reused. See
  [Pterodactyl API](docs/api/pterodactyl.md).
- The Pterodactyl import keeps API keys and backups. With the `APP_KEY`,
  Pterodactyl's account and application keys (`ptlc_`, `ptla_`) keep working
  as they are, so bots and billing modules need no new key; keys limited to
  IP addresses or to part of the application API are reported and left out.
  Finished backups come over: `adopt-wings` takes the archives Wings kept on
  each node (`--backups`, default `/var/lib/pterodactyl/backups`), and
  backups in S3 are found where Pterodactyl put them once GamePanel uses the
  same bucket.
- Locations group nodes by data centre or region: `location_ids` on
  `POST /api/servers`, `/api/locations`, and a picker in each node's settings.
- The Pterodactyl import keeps locations, and the ids of locations, nodes,
  eggs and servers, so a billing system's products keep pointing at them.
- `/server/<identifier>`, Pterodactyl's address for a server, opens it in
  GamePanel, so links billing modules give customers work.
- Accounts can carry a bcrypt password hash from Pterodactyl (`$2y$`), so
  people moved over by the coming Pterodactyl import keep their password. The
  first sign-in replaces it with an Argon2id hash; bcrypt hashes are never
  written, and ones with a cost above 14 are refused.

### Fixed

- Suspending a running server now stops it even when the suspension comes
  with other changes, such as a new image. Before, such a server kept running
  until its next restart.
- Errors from the Pterodactyl client API now carry the status as a number
  (`"status": "404"`), as Pterodactyl's do, instead of its text.
- After a restart, a server could be left without a console, and a stop sent
  right after the restart could be lost and wait out the full 30-second
  graceful stop. A run's console now belongs to that run: it is let go as soon
  as the run ends, and an old run's stream can no longer take the new run's.

### Security

- Downloading a file from a URL no longer connects to 6to4 (`2002::/16`)
  addresses that wrap a private IPv4 address, or to IPv4-compatible (`::/96`)
  addresses. Only nodes with such a tunnel set up by hand could have reached
  their own network that way.
- `install.sh node` runs Docker's install script only from a pinned
  docker/docker-install commit whose SHA-256 matches, instead of piping
  get.docker.com straight into `sh`.

## [0.1.1] - 2026-11-24

### Security

- Releases sign `checksums.txt` with Sigstore (`checksums.txt.sigstore.json`) and
  publish GitHub build provenance for every archive. See
  [Verifying a release](docs/panel/installing.md#verifying-a-release).
- The panel and daemon images are built from base images pinned by digest.

## [0.1.0] - 2026-11-24

The first release. GamePanel is pre-alpha: it works end to end and is well
tested, but it has not run in production yet.

### Added

- **Panel and daemon**: one Go binary each; SQLite database; nodes dial out
  to the panel over a websocket.
- **Servers**: power controls, live console, CPU, memory and disk charts with
  30 days of history, per-server limits including network bandwidth, crash
  detection and restart, suspension.
- **Eggs**: Pterodactyl PTDL v1 and v2 eggs import unchanged, install
  scripts included; GamePanel's own Minecraft eggs and Java images.
- **Files and SFTP**: browse, edit, search, upload folders, compress and
  extract, pull from a URL; all access goes through `os.Root`.
- **Mods**: Modrinth search and one-click install, verified by SHA-512.
- **Startup, network, databases, backups (local or S3), schedules.**
- **Access**: subusers, invitations, activity log, audit log.
- **Accounts**: passkeys, TOTP with recovery codes, single sign-on (GitHub,
  Discord, OpenID Connect), password reset, API keys, session limits; mapped
  to OWASP ASVS 5.0.0 in `docs/asvs.md`.
- **APIs**: OpenAPI 3.1 for everything the UI does; a Pterodactyl-compatible
  client API; a shop API for billing integrations.
- **Releases**: `panel version` / `daemon version`, static linux amd64 and
  arm64 archives with checksums, `ghcr.io/zsombiihun/gamepanel` and
  `gamepanel-daemon` images, `compose.yml`, systemd units and an installer
  (`scripts/install.sh`).
- **Translations**: every UI string is in one English file, ready for Crowdin
  (`crowdin.yml`). The UI follows the browser's language once others exist.

### Changed

- **Daemon**: `GAMEPANEL_PANEL_URL` accepts the panel's plain address
  (`https://panel.example.com`); `http(s)` becomes `ws(s)` and
  `/daemon/connect` is added. A bad scheme stops the daemon at start-up
  instead of failing every reconnect.
- **New server**: the node and game are picked for you when there is only one.

### Fixed

- A deleted or inaccessible server shows a "Server not found" page with a way
  back, instead of a bare error and a "… / Console" breadcrumb.
- Files toolbar fits on one line on phones.
- The "New backup" form closes once the backup is made; before, it stayed open
  over the list and hid the Restore buttons. It and the server's ⋯ menu now
  also close on Escape or a click outside, and the menu closes after a choice.
- A subuser following a link to a tab they may not open (Files, Backups, …)
  lands on one they may, instead of a permission error.
- A new server whose game has no install script now says
  `[gamepanel] install complete` on its console, like one that has.
- "Backups kept" counted "of 20" in English in every language.

[Unreleased]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.4.2...HEAD
[0.4.2]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/ZsombiiHUN/gamepanel/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ZsombiiHUN/gamepanel/releases/tag/v0.1.0
