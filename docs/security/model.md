# Security model

A game panel runs code that strangers upload, for people who did not write it, on machines you care about. This page says what GamePanel protects, how, and where the limits are.

For account security mapped to OWASP ASVS 5.0.0, with tests and known gaps, see [Account security and ASVS](/asvs).

## Who is trusted

| Party | Trusted with |
|---|---|
| Panel admins | Everything. An admin can run any image with any startup command on any node |
| Server owners | Their servers, within the limits an admin set |
| Subusers | Only the permissions they were given, on that server |
| Game server code | **Nothing.** Treated as hostile |
| Nodes | Their own servers. A node cannot act on another node's servers |
| The network | Nothing; use HTTPS and `wss://`. Every connection GamePanel makes itself uses [post-quantum key exchange](/security/post-quantum) |

## Game servers are untrusted

Each game server runs in its own Docker container with:

- **every Linux capability dropped**, and `no-new-privileges`;
- the user that owns its folder, not root: a system user of its own (`gamepanel-game`, made by the installer), not a person's account;
- an init process, a process limit (1024 by default) and a memory limit, with no swap unless an admin allows it;
- only its own folder mounted, and a read-only root filesystem: besides its folder it can write only to a `/tmp` held in memory (100 MB, counted against its memory limit), and to `VOLUME`s its image declares, which are held in memory the same way;
- its own ports published, nothing else;
- a log that rotates (3 × 10 MB), so console output cannot fill the node's disk;
- a network of its own kind: it cannot reach other servers' unpublished ports, the node's own services (SSH, the panel, SFTP, databases) or cloud metadata addresses. See [Server isolation](/nodes/isolation).

Install scripts run in a separate container on the same network, with `no-new-privileges`, only the capabilities that installing packages and handing files to the game's user need, a 30-minute limit and at least 1 GB of memory. Its root filesystem is writable, so scripts can install packages, and it is removed when the script ends.

Containers share the host kernel. A kernel bug can still let a container escape; keep nodes patched, and do not run game servers on a machine that holds anything more valuable than other game servers.

## Files

All file access on a node, from the panel, SFTP, backups, restores and archive extraction, goes through Go's `os.Root`, which refuses paths that leave the server's folder, including through symlinks the server itself created. This is the class of bug behind several Pterodactyl Wings vulnerabilities, and it is tested against hostile symlinks. Backups skip symlinks and special files instead of following them. Restores are capped at 200 GiB to stop decompression bombs.

## Egg variables never reach a shell as text

Pterodactyl pastes variable values into the startup command, which has led to command injection and token leaks. GamePanel turns `{{VAR}}` into `${VAR}` and passes values only as environment variables, so a value is never parsed as shell syntax. No panel or node secret is ever substituted into a command or install script. Only variables the egg declares can be set, so nobody can inject `LD_PRELOAD` or override `SERVER_PORT`.

## Nodes

- A node's token is stored hashed in the panel and shown once.
- The node dials out; it has no open control port to attack.
- The panel checks every order against its own records, and a node may only ask about its own servers (for example, an SFTP login check for a server on another node is refused).
- Nodes never get S3 credentials, only presigned URLs for single objects.
- "Pull from URL" cannot reach private or local addresses unless the node operator allows it.

## The web interface and API

- Sessions are opaque random tokens; only their hash is stored. Cookies are `HttpOnly`, `SameSite=Lax`, and over HTTPS `__Host-` prefixed and `Secure`.
- Changes must come from the panel's own origin (checked against `Origin` and `Sec-Fetch-Site`), on top of `SameSite`.
- Websockets check their origin, so another site cannot open a console in your name.
- API answers are never cached. Responses carry `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy: same-origin`, a `Permissions-Policy` that turns off device features, and HSTS over HTTPS.
- The app is served with a strict `Content-Security-Policy`: scripts run only from the panel itself (and its one inline theme script, by hash), no plugins, no `<base>`, no framing. Console output, file contents and mod listings cannot run as script even if one slipped past React's escaping.
- The panel closes idle keep-alive connections after two minutes.
- Strangers get `404` for servers they cannot see, so IDs cannot be probed.
- Rate limits on sign-in, password resets, two-factor codes and SFTP logins.

## Webhooks and database hosts

Admins choose webhook addresses and database hosts. Webhooks cannot reach private, loopback or link-local addresses (checked on every connection, after DNS) unless the operator sets `GAMEPANEL_WEBHOOK_ALLOW_PRIVATE=1`, because a delivery records the start of the answer. Database hosts can be anywhere the panel can reach, by design. Either way an admin API key is as powerful as an admin: give it only to systems you trust that much.

## What is not protected yet

- The daemon accepts a plain `ws://` panel address for a remote node. Always use `wss://`.
- API keys have no scopes: a key can do everything its account can.
- Sign-up as `open` lets anyone make an account; the default is invitation only.
- Two factors are not required unless `GAMEPANEL_REQUIRE_MFA` is set.

## Reporting a vulnerability

Report it privately, as described in [SECURITY.md](https://github.com/ZsombiiHUN/gamepanel/blob/main/SECURITY.md). Please do not open a public issue.
