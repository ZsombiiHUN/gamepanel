import { api, call } from "../../api/client";

export type StepId = "unlock" | "account" | "panel" | "games" | "node" | "review";

export const STEPS: StepId[] = ["unlock", "account", "panel", "games", "node", "review"];

export type Signup = "invite" | "open";

export type Mfa = "off" | "admins" | "all";
export const MFAS: Mfa[] = ["off", "admins", "all"];

export interface Draft {
  code: string;
  email: string;
  password: string;
  confirm: string;
  panelName: string;
  publicUrl: string;
  signup: Signup;
  mfa: Mfa;
  templates: string[];
  addNode: boolean;
  nodeName: string;
  portStart: string;
  portEnd: string;
  memoryGb: string;
  diskGb: string;
}

/** Setup settings by key; a key may be missing. */
export type SettingMap = Partial<Record<string, { key: string; value: string; locked: boolean }>>;

export interface Template {
  id: string;
  game: string;
  name: string;
  description: string;
}

/** Sets one field of the draft. */
export type SetDraft = <K extends keyof Draft>(k: K, v: Draft[K]) => void;

export type Finished = Awaited<ReturnType<typeof finishSetup>>;

export function finishSetup(d: Draft, locked: Set<string>) {
  const gb = (v: string) => Math.max(0, Math.round(Number(v || 0) * 1024));
  return call(
    api.POST("/setup", {
      body: {
        code: d.code,
        email: d.email.trim(),
        password: d.password,
        ...(locked.has("panel_name") ? {} : { panel_name: d.panelName.trim() }),
        ...(locked.has("public_url") ? {} : { public_url: d.publicUrl.trim() }),
        ...(locked.has("signup") ? {} : { signup: d.signup }),
        ...(locked.has("require_mfa") ? {} : { require_mfa: d.mfa }),
        templates: d.templates,
        ...(d.addNode
          ? {
              node: {
                name: d.nodeName.trim(),
                port_start: Number(d.portStart),
                port_end: Number(d.portEnd),
                memory_mb: gb(d.memoryGb),
                disk_mb: gb(d.diskGb),
              },
            }
          : {}),
      },
    }),
  );
}

/** "k7qmxpad9rtc" -> "K7QM-XPAD-9RTC" while typing. */
export function formatCode(v: string) {
  const raw = v
    .toUpperCase()
    .replace(/[^A-Z0-9]/g, "")
    .slice(0, 12);
  return raw.match(/.{1,4}/g)?.join("-") ?? "";
}

export const ENV_NAMES: Record<string, string> = {
  panel_name: "GAMEPANEL_NAME",
  public_url: "GAMEPANEL_PUBLIC_URL",
  signup: "GAMEPANEL_SIGNUP",
  require_mfa: "GAMEPANEL_REQUIRE_MFA",
};
