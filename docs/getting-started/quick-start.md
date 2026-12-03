# Try it locally

This runs the panel and a daemon on your own machine. With the fake runtime you need no Docker at all: servers look real in the interface but no containers start. It is the quickest way to look around.

For a real installation, follow [Installing the panel](/panel/installing) instead.

## 1. Build

```sh
git clone https://github.com/ZsombiiHUN/gamepanel && cd gamepanel
make web build       # builds the interface, then bin/panel and bin/daemon
```

## 2. Start the panel

```sh
export GAMEPANEL_DB=./panel.db
bin/panel                                # http://127.0.0.1:8080
```

::: tip
Every `bin/panel` command opens the database. Without `GAMEPANEL_DB` it uses `./panel.db` in the current folder and creates `panel.db.key` next to it, so set `GAMEPANEL_DB` first.
:::

Open <http://127.0.0.1:8080>. A new panel shows [first-run setup](/panel/installing#_4-finish-setup-in-the-browser). It first asks for the **setup code**, which the panel writes to its log when it starts. You can also print it from another terminal:

```sh
GAMEPANEL_DB=./panel.db bin/panel setup-code
```

Then make your admin account, keep the default settings, and tick the Minecraft games. At **First node**, choose **Add one now** and give it a port range (for example `25565`–`25600`). Copy the token it shows at the end. It is shown **only once**.

Prefer the terminal? `bin/panel create-admin you@example.com` prints a random password once and skips setup. Then add the node yourself under **Nodes → Create node**.

## 3. Start the daemon

In another terminal, with the node's token:

```sh
# Fake runtime: no containers
GAMEPANEL_NODE_TOKEN=<token> GAMEPANEL_RUNTIME=fake bin/daemon

# Or real servers, if Docker is running
GAMEPANEL_NODE_TOKEN=<token> bin/daemon
```

The node shows as online on the **Nodes** page within a second or two.

## 4. Import an egg (optional)

If you ticked the Minecraft games in setup, they are already there; skip this step. For anything else, open **Eggs** and import a Pterodactyl egg file (a `.json` file). The community collection at [pelican-eggs](https://github.com/pelican-eggs) works as it is. See [Eggs](/admin/eggs).

## 5. Create a server

Choose **New server**, pick the egg, set memory and disk, and create it. The server installs in the background; its console shows the install script's output. When it reads **Offline**, press **Start**.

<Shot name="new" alt="The New server page: pick a game, name it, choose a node and set limits" />

## Next

- [How it works](/getting-started/architecture)
- [Installing the panel](/panel/installing) for a real setup
