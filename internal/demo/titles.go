package demo

import (
	"fmt"
	"strings"
	"time"
)

// title is one kind of simulated game.
type title struct {
	name      string
	minecraft bool
	version   string
	motd      string
	load      float64 // how busy it is at its peak, 0 to 1
	players   []string
	bootLines []string // PORT is replaced
	chatter   []string
	bye       []string
	replies   map[string][]string
	extra     map[string]string // files besides the common ones
}

// kindVar is the egg variable that says which title a server plays.
const kindVar = "DEMO_KIND"

// Commands visitors may send. Free text is refused: everyone shares the same
// consoles, so it would be a message board for strangers.
var commands = []string{"help", "list", "tps", "version", "plugins", "save-all"}

func (t title) stamp(line string) string {
	if t.minecraft {
		return "[" + time.Now().UTC().Format("15:04:05") + " INFO]: " + line
	}
	return time.Now().UTC().Format("01/02/2006 15:04:05") + ": " + line
}

func (t title) boot(port string) []string {
	out := make([]string, len(t.bootLines))
	for i, l := range t.bootLines {
		out[i] = strings.ReplaceAll(l, "PORT", port)
	}
	return out
}

func (t title) answer(cmd string) []string {
	if a, ok := t.replies[cmd]; ok {
		return a
	}
	switch cmd {
	case "help":
		return []string{"This is a simulated server. Commands: " + strings.Join(commands, ", ")}
	case "list":
		return []string{fmt.Sprintf("There are %d of a max of 60 players online: %s", len(t.players), strings.Join(t.players, ", "))}
	case "version":
		return []string{"This server is running " + t.version + " (simulated)"}
	case "save-all":
		return []string{"Saving the game (this may take a moment!)", "Saved the game"}
	}
	return []string{"Unknown command. Type \"help\" for help."}
}

func (t title) files(port string) map[string]string {
	f := map[string]string{}
	if t.minecraft {
		f["eula.txt"] = "# https://aka.ms/MinecraftEULA\neula=true\n"
		f["server.properties"] = "#Minecraft server properties\nserver-port=" + port + "\nmotd=" + t.motd +
			"\nmax-players=60\ndifficulty=normal\ngamemode=survival\nonline-mode=true\npvp=true\nview-distance=10\nsimulation-distance=8\nwhite-list=false\nspawn-protection=16\nlevel-name=world\n"
		f["ops.json"] = "[]\n"
		f["whitelist.json"] = "[]\n"
		f["banned-players.json"] = "[]\n"
		f["world/level.dat"] = strings.Repeat("\x00", 4096)
		f["world/region/r.0.0.mca"] = strings.Repeat("\x00", 256<<10)
		f["world/region/r.0.-1.mca"] = strings.Repeat("\x00", 192<<10)
	}
	var log strings.Builder
	for _, l := range append(t.boot(port), t.chatter...) {
		log.WriteString(t.stamp(l) + "\n")
	}
	f["logs/latest.log"] = log.String()
	for name, content := range t.extra {
		f[name] = content
	}
	return f
}

// titleOf picks the title for a server: by its egg's DEMO_KIND, else Paper.
func titleOf(_ string, env map[string]string) title {
	if t, ok := titles[env[kindVar]]; ok {
		return t
	}
	return titles["paper"]
}

var paperBye = []string{"Stopping the server", "Stopping server", "Saving players", "Saving worlds", "Saving chunks for level 'ServerLevel[world]'/minecraft:overworld", "All dimensions are saved"}

var titles = map[string]title{
	"paper": {
		name: "Paper", minecraft: true, version: "Paper 1.21.11", load: 0.55,
		motd:    "§aSurvival SMP §7- §fsimulated by GamePanel",
		players: []string{"MapleFox", "NorthPixel", "Quartzy", "TinyCreeper", "Oakley_"},
		bootLines: []string{
			"Starting minecraft server version 1.21.11", "Loading properties", "Default game type: SURVIVAL",
			"Starting Minecraft server on 0.0.0.0:PORT", "[LuckPerms] Enabling LuckPerms v5.5.17", "[Chunky] Enabling Chunky v1.4.40",
			"[spark] Enabling spark v1.10.152", "Preparing level \"world\"", "Preparing spawn area: 100%", "Done (8.412s)! For help, type \"help\"",
		},
		chatter: []string{
			"Quartzy joined the game", "<MapleFox> anyone selling glowstone?", "<NorthPixel> check the market at spawn", "TinyCreeper has made the advancement [Diamonds!]",
			"<TinyCreeper> finally!!", "Oakley_ was slain by Zombie", "<Oakley_> brb getting my stuff", "Saved the game", "<Quartzy> who built that bridge, it looks great",
		},
		bye: paperBye,
		replies: map[string][]string{
			"tps":     {"TPS from last 1m, 5m, 15m: 20.0, 20.0, 19.98"},
			"plugins": {"Server Plugins (3): Chunky, LuckPerms, spark"},
		},
		extra: map[string]string{
			"plugins/LuckPerms/config.yml": "server: survival\nuse-server-uuid-cache: false\nstorage-method: h2\n",
			"plugins/Chunky/config.yml":    "version: 2\nlanguage: en\ncontinue-on-restart: false\n",
			"config/paper-global.yml":      "_version: 30\nchunk-loading-basic:\n  autoconfig-send-distance: true\n",
			"bukkit.yml":                   "settings:\n  allow-end: true\n  shutdown-message: Server closed\n",
		},
	},
	"fabric": {
		name: "Fabric", minecraft: true, version: "Fabric 1.21.11", load: 0.7,
		motd:    "§bModded Create §7- §fsimulated by GamePanel",
		players: []string{"CogWright", "BeltQueen", "Steamy"},
		bootLines: []string{
			"Loading Minecraft 1.21.11 with Fabric Loader 0.18.2", "Loading 4 mods: fabric-api, lithium, ferritecore, sodium", "Starting Minecraft server on *:PORT",
			"Preparing level \"world\"", "Preparing spawn area: 100%", "Done (14.027s)! For help, type \"help\"",
		},
		chatter: []string{"<CogWright> the train station is done", "BeltQueen joined the game", "<Steamy> mind the gap", "Saved the game"},
		bye:     paperBye,
		replies: map[string][]string{"tps": {"TPS: 20.0 (simulated)"}, "plugins": {"This server uses mods: fabric-api, lithium, ferritecore, sodium"}},
		extra:   map[string]string{"config/lithium.properties": "# Lithium\nmixin.ai=true\n"},
	},
	"valheim": {
		name: "Valheim", version: "Valheim l-0.221.4", load: 0.4, players: []string{"Astrid", "Bjorn"},
		bootLines: []string{"Valheim version: l-0.221.4 (network version 35)", "Load world: Midgard", "Opened Steam server on port PORT", "Game server connected"},
		chatter:   []string{"Got character ZDOID from Astrid", "World saved ( 84.219ms )", "Random event set: army_eikthyr", "Got character ZDOID from Bjorn"},
		bye:       []string{"Game - OnApplicationQuit", "World saved ( 91.044ms )", "Net scene destroyed"},
		extra:     map[string]string{"adminlist.txt": "// List admin players ID ONE per line\n", "worlds_local/Midgard.fwl": strings.Repeat("\x00", 1024)},
	},
	"terraria": {
		name: "Terraria", version: "Terraria Server v1.4.4.9", load: 0.25, players: []string{"Guide_Fan"},
		bootLines: []string{"Terraria Server v1.4.4.9", "Loading world data: 100%", "Listening on port PORT", "Server started"},
		chatter:   []string{"Guide_Fan has joined.", "Saving world data: 100%", "The Blood Moon is rising..."},
		bye:       []string{"Saving world data: 100%", "Backing up world file"},
		extra:     map[string]string{"serverconfig.txt": "world=/home/container/worlds/Hardmode.wld\nmaxplayers=16\ndifficulty=1\nautocreate=2\n"},
	},
}
