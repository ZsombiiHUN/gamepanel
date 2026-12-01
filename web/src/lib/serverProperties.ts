import i18n from "../i18n";

/** Parses a Java .properties file into its key/value pairs (comments and blank lines skipped). */
export function parseProperties(text: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const { key, value } of logicalLines(text)) if (key !== null) out.set(key, value);
  return out;
}

export interface Logical {
  raw: string; // the physical line(s), joined with \n
  key: string | null;
  value: string;
}

export function logicalLines(text: string): Logical[] {
  const phys = text.replace(/\r\n?/g, "\n").split("\n");
  if (phys.length && phys[phys.length - 1] === "") phys.pop();
  const out: Logical[] = [];
  for (let i = 0; i < phys.length; i++) {
    let raw = phys[i] ?? "";
    let joined = raw.replace(/^\s+/, "");
    if (joined === "" || joined.startsWith("#") || joined.startsWith("!")) {
      out.push({ raw, key: null, value: "" });
      continue;
    }
    // A line ending in an odd number of backslashes continues on the next.
    while (/(?:^|[^\\])(?:\\\\)*\\$/.test(joined) && i + 1 < phys.length) {
      i++;
      const next = phys[i] ?? "";
      raw += "\n" + next;
      joined = joined.slice(0, -1) + next.replace(/^\s+/, "");
    }
    const m = /^((?:\\.|[^=:\s\\])*)\s*[=:]?\s*(.*)$/s.exec(joined);
    out.push({ raw, key: unescape(m?.[1] ?? joined), value: unescape(m?.[2] ?? "") });
  }
  return out;
}

export function unescape(s: string): string {
  return s.replace(/\\(u[0-9a-fA-F]{4}|.)/g, (_, c: string) => {
    if (c.length === 5) return String.fromCharCode(parseInt(c.slice(1), 16));
    return ({ n: "\n", t: "\t", r: "\r", f: "\f" } as Record<string, string>)[c] ?? c;
  });
}

export function escapeValue(v: string): string {
  let out = "";
  for (const ch of v) {
    const c = ch.codePointAt(0) ?? 0;
    if (ch === "\\") out += "\\\\";
    else if (ch === "\n") out += "\\n";
    else if (ch === "\r") out += "\\r";
    else if (ch === "\t") out += "\\t";
    else if (ch === "=" || ch === ":" || ch === "#" || ch === "!") out += "\\" + ch;
    else if (c > 0x7e || c < 0x20) {
      // Old servers read the file as Latin-1; \u escapes work everywhere.
      for (const unit of ch.split("").map((u) => u.charCodeAt(0)))
        out += "\\u" + unit.toString(16).padStart(4, "0");
    } else out += ch;
  }
  return out.startsWith(" ") ? "\\" + out : out;
}

/**
 * Sets keys in a .properties file, keeping every other line (comments, order, unknown keys) as it was.
 * New keys go at the end.
 */
export function setProperties(text: string, changes: Record<string, string>): string {
  const todo = new Map(Object.entries(changes));
  const lines = logicalLines(text).map((l) => {
    if (l.key === null || !todo.has(l.key)) return l.raw;
    const v = todo.get(l.key) ?? "";
    todo.delete(l.key);
    return `${l.key}=${escapeValue(v)}`;
  });
  for (const [k, v] of todo) lines.push(`${k}=${escapeValue(v)}`);
  return lines.join("\n") + "\n";
}

export interface PropField {
  key: string;
  label: string;
  type: "text" | "number" | "bool" | "select";
  options?: string[];
  min?: number;
  max?: number;
  hint?: string;
  def: string;
  /** A text that may span this many lines (the MOTD has two). */
  lines?: number;
}

/** The settings people change most, grouped. Anything else is under "All settings". */
export const PROPERTY_GROUPS: { id: string; title: string; fields: PropField[] }[] = [
  {
    id: "general",
    get title() {
      return i18n.t("minecraftProps.groups.general");
    },
    fields: [
      {
        key: "motd",
        get label() {
          return i18n.t("minecraftProps.fields.motd.label");
        },
        type: "text",
        lines: 2,
        def: "A Minecraft Server",
        get hint() {
          return i18n.t("minecraftProps.fields.motd.hint");
        },
      },
      {
        key: "max-players",
        get label() {
          return i18n.t("minecraftProps.fields.maxPlayers.label");
        },
        type: "number",
        min: 1,
        max: 10000,
        def: "20",
      },
      {
        key: "online-mode",
        get label() {
          return i18n.t("minecraftProps.fields.onlineMode.label");
        },
        type: "bool",
        def: "true",
        get hint() {
          return i18n.t("minecraftProps.fields.onlineMode.hint");
        },
      },
      {
        key: "white-list",
        get label() {
          return i18n.t("minecraftProps.fields.whiteList.label");
        },
        type: "bool",
        def: "false",
        get hint() {
          return i18n.t("minecraftProps.fields.whiteList.hint");
        },
      },
      {
        key: "enforce-whitelist",
        get label() {
          return i18n.t("minecraftProps.fields.enforceWhitelist.label");
        },
        type: "bool",
        def: "false",
      },
      {
        key: "enable-status",
        get label() {
          return i18n.t("minecraftProps.fields.enableStatus.label");
        },
        type: "bool",
        def: "true",
      },
      {
        key: "hide-online-players",
        get label() {
          return i18n.t("minecraftProps.fields.hideOnlinePlayers.label");
        },
        type: "bool",
        def: "false",
      },
    ],
  },
  {
    id: "gameplay",
    get title() {
      return i18n.t("minecraftProps.groups.gameplay");
    },
    fields: [
      {
        key: "gamemode",
        get label() {
          return i18n.t("minecraftProps.fields.gamemode.label");
        },
        type: "select",
        options: ["survival", "creative", "adventure", "spectator"],
        def: "survival",
      },
      {
        key: "force-gamemode",
        get label() {
          return i18n.t("minecraftProps.fields.forceGamemode.label");
        },
        type: "bool",
        def: "false",
      },
      {
        key: "difficulty",
        get label() {
          return i18n.t("minecraftProps.fields.difficulty.label");
        },
        type: "select",
        options: ["peaceful", "easy", "normal", "hard"],
        def: "easy",
      },
      {
        key: "hardcore",
        get label() {
          return i18n.t("minecraftProps.fields.hardcore.label");
        },
        type: "bool",
        def: "false",
      },
      {
        key: "pvp",
        get label() {
          return i18n.t("minecraftProps.fields.pvp.label");
        },
        type: "bool",
        def: "true",
      },
      {
        key: "allow-flight",
        get label() {
          return i18n.t("minecraftProps.fields.allowFlight.label");
        },
        type: "bool",
        def: "false",
        get hint() {
          return i18n.t("minecraftProps.fields.allowFlight.hint");
        },
      },
      {
        key: "spawn-protection",
        get label() {
          return i18n.t("minecraftProps.fields.spawnProtection.label");
        },
        type: "number",
        min: 0,
        max: 1000,
        def: "16",
      },
      {
        key: "enable-command-block",
        get label() {
          return i18n.t("minecraftProps.fields.enableCommandBlock.label");
        },
        type: "bool",
        def: "false",
      },
      {
        key: "allow-nether",
        get label() {
          return i18n.t("minecraftProps.fields.allowNether.label");
        },
        type: "bool",
        def: "true",
      },
      {
        key: "spawn-monsters",
        get label() {
          return i18n.t("minecraftProps.fields.spawnMonsters.label");
        },
        type: "bool",
        def: "true",
      },
    ],
  },
  {
    id: "performance",
    get title() {
      return i18n.t("minecraftProps.groups.performance");
    },
    fields: [
      {
        key: "view-distance",
        get label() {
          return i18n.t("minecraftProps.fields.viewDistance.label");
        },
        type: "number",
        min: 2,
        max: 32,
        def: "10",
        get hint() {
          return i18n.t("minecraftProps.fields.viewDistance.hint");
        },
      },
      {
        key: "simulation-distance",
        get label() {
          return i18n.t("minecraftProps.fields.simulationDistance.label");
        },
        type: "number",
        min: 2,
        max: 32,
        def: "10",
        get hint() {
          return i18n.t("minecraftProps.fields.simulationDistance.hint");
        },
      },
      {
        key: "max-tick-time",
        get label() {
          return i18n.t("minecraftProps.fields.maxTickTime.label");
        },
        type: "number",
        min: -1,
        max: 600000,
        def: "60000",
        get hint() {
          return i18n.t("minecraftProps.fields.maxTickTime.hint");
        },
      },
      {
        key: "network-compression-threshold",
        get label() {
          return i18n.t("minecraftProps.fields.networkCompressionThreshold.label");
        },
        type: "number",
        min: -1,
        max: 65535,
        def: "256",
      },
      {
        key: "entity-broadcast-range-percentage",
        get label() {
          return i18n.t("minecraftProps.fields.entityBroadcastRangePercentage.label");
        },
        type: "number",
        min: 10,
        max: 1000,
        def: "100",
      },
      {
        key: "sync-chunk-writes",
        get label() {
          return i18n.t("minecraftProps.fields.syncChunkWrites.label");
        },
        type: "bool",
        def: "true",
      },
    ],
  },
];

/** Keys the panel sets itself on every start; editing them here would be overwritten. */
export const MANAGED_KEYS = new Set(["server-port", "query.port"]);

/** Checks a value for a field; returns a message or null. */
export function checkField(f: PropField, v: string): string | null {
  if (f.type === "number") {
    if (!/^-?\d+$/.test(v.trim())) return i18n.t("minecraftProps.check.wholeNumber");
    const n = Number(v);
    if (f.min !== undefined && n < f.min)
      return i18n.t("minecraftProps.check.atLeast", { min: f.min });
    if (f.max !== undefined && n > f.max)
      return i18n.t("minecraftProps.check.atMost", { max: f.max });
  }
  if (f.type === "text" && v.length > 1024) return i18n.t("minecraftProps.check.tooLong");
  if (f.type === "text" && v.split("\n").length > (f.lines ?? 1))
    return f.lines
      ? i18n.t("minecraftProps.check.maxLines", { count: f.lines })
      : i18n.t("minecraftProps.check.oneLine");
  return null;
}

// ---- MOTD ------------------------------------------------------------------------
