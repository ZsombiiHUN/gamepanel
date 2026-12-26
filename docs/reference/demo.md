---
description: Run a public, read-only GamePanel demo with simulated game servers.
---

# Public demo

`cmd/demo` is GamePanel with simulated game servers, for letting people click around before they install it. The panel, the daemon and the interface are the real ones. Only the games are made up: no container is started, so it needs no Docker socket and no game files.

## Try it locally

```sh
go run ./cmd/demo     # http://127.0.0.1:8080, no sign-in
```

## Put it online

You need a small Linux machine with Docker and a domain that points at it. Do not run it next to a real panel.

```sh
git clone https://github.com/ZsombiiHUN/gamepanel && cd gamepanel/deploy/demo
echo GAMEPANEL_DOMAIN=demo.example.com > .env
docker compose up -d --build
```

To update it, run `git pull` and the last command again. It keeps nothing between restarts.

| Variable | Default | What it does |
|---|---|---|
| `GAMEPANEL_ADDR` | `127.0.0.1:8080` | Listen address |
| `GAMEPANEL_TRUSTED_PROXIES` | none | Your reverse proxy's addresses, so limits count each visitor and not the proxy |
| `GAMEPANEL_DEMO_SITE` | the README's quick start | Where the banner's **Install GamePanel** link goes (https only) |

## What visitors can do

Everyone shares one admin session that stays inside the process, so there is no password to give out.

- **Look at everything**: servers, files, backups, nodes, eggs, the audit log.
- **Start, stop, restart and kill servers.** Every 5 minutes servers go back to how they were, and what visitors did leaves the activity log.
- **Send a few console commands**: `help`, `list`, `tps`, `version`, `plugins` and `save-all`. Other text is refused, because everyone sees the same console.

Every other change is refused by `internal/demo/guard.go` before it reaches the panel. It lists what is allowed, so a new API endpoint stays closed until someone adds it there.

Visitors' addresses and browsers never reach the panel, so they do not show up in its audit log or session list. Requests, open consoles, downloads and searches on Modrinth are limited per visitor. Pages ask search engines not to list them.
