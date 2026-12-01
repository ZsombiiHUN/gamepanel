import type { ReactNode } from "react";
import { Check, Lock, Terminal } from "lucide-react";
import { useTranslation } from "react-i18next";
import { CopyButton, Field, ServerIcon } from "../../components/ui";
import {
  ENV_NAMES,
  type Draft,
  type Mfa,
  type SetDraft,
  type SettingMap,
  type Signup,
  type Template,
} from "./model";

export function UnlockStep({ code, onChange }: { code: string; onChange: (v: string) => void }) {
  const { t } = useTranslation();
  const journal = "sudo journalctl -u gamepanel | grep setup_code";
  const cli =
    "sudo runuser -u gamepanel -- sh -c 'set -a; . /etc/gamepanel/panel.env; exec panel setup-code'";
  return (
    <div className="space-y-6">
      <Field label={t("setupPage.setupCode")}>
        {(fid) => (
          <input
            id={fid}
            className="input h-14 text-center font-mono text-2xl tracking-[0.3em] uppercase"
            autoComplete="one-time-code"
            spellCheck={false}
            autoCapitalize="characters"
            autoFocus
            required
            placeholder={t("setupPage.codePlaceholder")}
            maxLength={14}
            value={code}
            onChange={(e) => onChange(e.target.value)}
          />
        )}
      </Field>
      <div className="rounded-xl border border-line bg-zinc-900">
        <div className="flex items-center gap-2 border-b border-line px-4 py-3 text-sm text-zinc-300">
          <Terminal className="h-4 w-4 text-zinc-500" aria-hidden /> {t("setupPage.whereIsTheCode")}
        </div>
        <div className="space-y-4 p-4 text-[13px] text-zinc-400">
          <p>{t("setupPage.codeInLog")}</p>
          <CommandLine text={journal} />
          <p>{t("setupPage.codeFromCli")}</p>
          <CommandLine text={cli} />
          <p className="text-xs text-zinc-500">{t("setupPage.codeDocker")}</p>
        </div>
      </div>
    </div>
  );
}

function CommandLine({ text }: { text: string }) {
  return (
    <div className="flex items-center gap-2">
      <pre
        tabIndex={0}
        role="region"
        aria-label={text}
        className="min-w-0 flex-1 overflow-x-auto rounded-lg border border-line bg-well px-3 py-2 font-mono text-[12.5px] text-zinc-200 select-all"
      >
        <code>{text}</code>
      </pre>
      <CopyButton text={text} />
    </div>
  );
}

function LockedNote({ setting }: { setting: string }) {
  const { t } = useTranslation();
  return (
    <p className="mt-1.5 flex items-center gap-1.5 text-xs text-zinc-500">
      <Lock className="h-3 w-3" aria-hidden />{" "}
      {t("setupPage.lockedBy", { name: ENV_NAMES[setting] })}
    </p>
  );
}

export function PanelStep({
  d,
  set,
  settings,
}: {
  d: Draft;
  set: <K extends keyof Draft>(k: K, v: Draft[K]) => void;
  settings: SettingMap;
}) {
  const { t } = useTranslation();
  const lockedValue = (k: string) => (settings[k]?.locked ? settings[k].value : null);
  const httpOnly =
    !lockedValue("public_url") &&
    d.publicUrl.startsWith("http://") &&
    !/\/\/(localhost|127\.|\[::1\])/.test(d.publicUrl);
  return (
    <div className="space-y-7">
      <div className="space-y-4">
        <Field label={t("setupPage.panelName")} hint={t("setupPage.panelNameHint")}>
          {(fid) => (
            <input
              id={fid}
              className="input"
              maxLength={64}
              autoFocus
              placeholder={t("authLayout.gamepanel")}
              disabled={!!lockedValue("panel_name")}
              value={lockedValue("panel_name") ?? d.panelName}
              onChange={(e) => set("panelName", e.target.value)}
            />
          )}
        </Field>
        {settings.panel_name?.locked && <LockedNote setting="panel_name" />}
        <div>
          <Field label={t("setupPage.publicAddress")} hint={t("setupPage.publicAddressHint")}>
            {(fid) => (
              <input
                id={fid}
                className="input font-mono text-[13px]"
                type="url"
                inputMode="url"
                spellCheck={false}
                placeholder={t("setupPage.publicAddressPlaceholder")}
                disabled={!!lockedValue("public_url")}
                value={lockedValue("public_url") ?? d.publicUrl}
                onChange={(e) => set("publicUrl", e.target.value)}
              />
            )}
          </Field>
          {settings.public_url?.locked && <LockedNote setting="public_url" />}
          {httpOnly && (
            <p className="mt-1.5 text-xs text-warn-text">{t("setupPage.httpWarning")}</p>
          )}
        </div>
      </div>

      <Choice<Signup>
        legend={t("setupPage.whoCanSignUp")}
        name="signup"
        value={(lockedValue("signup") ?? d.signup) as Signup}
        locked={settings.signup?.locked ? "signup" : undefined}
        onChange={(v) => set("signup", v)}
        options={[
          {
            value: "invite",
            title: t("setupPage.signupInvite"),
            text: t("setupPage.signupInviteText"),
          },
          { value: "open", title: t("setupPage.signupOpen"), text: t("setupPage.signupOpenText") },
        ]}
      />
      <Choice<Mfa>
        legend={t("setupPage.twoFactor")}
        name="require_mfa"
        value={(lockedValue("require_mfa") ?? d.mfa) as Mfa}
        locked={settings.require_mfa?.locked ? "require_mfa" : undefined}
        onChange={(v) => set("mfa", v)}
        options={[
          {
            value: "admins",
            title: t("setupPage.mfaAdmins"),
            text: t("setupPage.mfaAdminsText"),
            badge: t("setupPage.recommended"),
          },
          { value: "all", title: t("setupPage.mfaAll"), text: t("setupPage.mfaAllText") },
          { value: "off", title: t("setupPage.mfaOff"), text: t("setupPage.mfaOffText") },
        ]}
      />
    </div>
  );
}

/** A group of radio cards. */
export function Choice<T extends string>({
  legend,
  name,
  value,
  options,
  onChange,
  locked,
}: {
  legend: string;
  name: string;
  value: T;
  options: { value: T; title: string; text: string; badge?: string }[];
  onChange: (v: T) => void;
  locked?: string;
}) {
  return (
    <fieldset disabled={!!locked}>
      <legend className="label">{legend}</legend>
      <div className="grid gap-2 sm:grid-cols-[repeat(auto-fit,minmax(0,1fr))]">
        {options.map((o) => (
          <label
            key={o.value}
            className={`relative flex cursor-pointer flex-col gap-1 rounded-xl border p-3.5 transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-zinc-400 ${
              value === o.value
                ? "border-zinc-300 bg-row-active"
                : "border-line hover:border-line-strong"
            } ${locked ? "cursor-not-allowed opacity-70" : ""}`}
          >
            <input
              type="radio"
              name={name}
              className="sr-only"
              checked={value === o.value}
              onChange={() => onChange(o.value)}
            />
            <span className="flex items-center justify-between gap-2 text-sm font-medium text-zinc-100">
              {o.title}
              {value === o.value ? (
                <span className="grid h-4 w-4 place-items-center rounded-full bg-zinc-100 text-zinc-950">
                  <Check className="h-3 w-3" aria-hidden />
                </span>
              ) : (
                <span className="h-4 w-4 rounded-full border border-line-strong" aria-hidden />
              )}
            </span>
            <span className="text-xs leading-relaxed text-zinc-400">{o.text}</span>
            {o.badge && (
              <span className="mt-1 w-fit rounded-md bg-good-bg px-1.5 py-0.5 text-[11px] text-good-text">
                {o.badge}
              </span>
            )}
          </label>
        ))}
      </div>
      {locked && <LockedNote setting={locked} />}
    </fieldset>
  );
}

export function GamesStep({
  templates,
  chosen,
  onChange,
}: {
  templates: Template[];
  chosen: string[];
  onChange: (v: string[]) => void;
}) {
  const { t } = useTranslation();
  const toggle = (tid: string) =>
    onChange(chosen.includes(tid) ? chosen.filter((x) => x !== tid) : [...chosen, tid]);
  const games = [...new Set(templates.map((x) => x.game))];
  return (
    <div className="space-y-6">
      {games.map((g) => {
        const list = templates.filter((x) => x.game === g);
        const all = list.every((x) => chosen.includes(x.id));
        return (
          <fieldset key={g} className="space-y-3">
            <div className="flex items-center justify-between">
              <legend className="text-sm font-medium text-zinc-200 capitalize">{g}</legend>
              <button
                type="button"
                className="link text-xs"
                onClick={() =>
                  onChange(
                    all
                      ? chosen.filter((c) => !list.some((x) => x.id === c))
                      : [...new Set([...chosen, ...list.map((x) => x.id)])],
                  )
                }
              >
                {all ? t("setupPage.selectNone") : t("setupPage.selectAll")}
              </button>
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              {list.map((x) => {
                const on = chosen.includes(x.id);
                return (
                  <label
                    key={x.id}
                    className={`flex cursor-pointer gap-3 rounded-xl border p-3 transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-zinc-400 ${
                      on ? "border-zinc-300 bg-row-active" : "border-line hover:border-line-strong"
                    }`}
                  >
                    <input
                      type="checkbox"
                      className="sr-only"
                      checked={on}
                      onChange={() => toggle(x.id)}
                    />
                    <ServerIcon name={x.name} size={40} />
                    <span className="min-w-0 flex-1">
                      <span className="flex items-center justify-between gap-2 text-sm font-medium text-zinc-100">
                        {x.name}
                        <span
                          className={`grid h-4 w-4 shrink-0 place-items-center rounded border ${on ? "border-zinc-100 bg-zinc-100 text-zinc-950" : "border-line-strong"}`}
                          aria-hidden
                        >
                          {on && <Check className="h-3 w-3" />}
                        </span>
                      </span>
                      <span className="mt-0.5 line-clamp-2 text-xs leading-relaxed text-zinc-400">
                        {x.description}
                      </span>
                    </span>
                  </label>
                );
              })}
            </div>
          </fieldset>
        );
      })}
      <p className="text-xs text-zinc-500">{t("setupPage.moreTemplatesLater")}</p>
    </div>
  );
}

export function NodeStep({ d, set }: { d: Draft; set: SetDraft }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <Choice<"now" | "later">
        legend={t("setupPage.firstNode")}
        name="add_node"
        value={d.addNode ? "now" : "later"}
        onChange={(v) => set("addNode", v === "now")}
        options={[
          { value: "now", title: t("setupPage.nodeNow"), text: t("setupPage.nodeNowText") },
          { value: "later", title: t("setupPage.nodeLater"), text: t("setupPage.nodeLaterText") },
        ]}
      />
      {d.addNode && (
        <div className="space-y-4 rounded-xl border border-line bg-zinc-900 p-5">
          <Field label={t("setupPage.nodeName")} hint={t("setupPage.nodeNameHint")}>
            {(fid) => (
              <input
                id={fid}
                className="input"
                required
                maxLength={64}
                value={d.nodeName}
                onChange={(e) => set("nodeName", e.target.value)}
              />
            )}
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t("nodesPage.portRangeStart")}>
              {(fid) => (
                <input
                  id={fid}
                  className="input font-mono"
                  type="number"
                  min={1024}
                  max={65535}
                  required
                  value={d.portStart}
                  onChange={(e) => set("portStart", e.target.value)}
                />
              )}
            </Field>
            <Field label={t("nodesPage.portRangeEnd")}>
              {(fid) => (
                <input
                  id={fid}
                  className="input font-mono"
                  type="number"
                  min={1024}
                  max={65535}
                  required
                  value={d.portEnd}
                  onChange={(e) => set("portEnd", e.target.value)}
                />
              )}
            </Field>
            <Field label={t("setupPage.memoryGb")} hint={t("setupPage.capacityHint")}>
              {(fid) => (
                <input
                  id={fid}
                  className="input font-mono"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="0"
                  value={d.memoryGb}
                  onChange={(e) => set("memoryGb", e.target.value)}
                />
              )}
            </Field>
            <Field label={t("setupPage.diskGb")} hint={t("setupPage.capacityHint")}>
              {(fid) => (
                <input
                  id={fid}
                  className="input font-mono"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="0"
                  value={d.diskGb}
                  onChange={(e) => set("diskGb", e.target.value)}
                />
              )}
            </Field>
          </div>
        </div>
      )}
    </div>
  );
}

export function ReviewStep({
  d,
  settings,
  templates,
  onEdit,
}: {
  d: Draft;
  settings: SettingMap;
  templates: Template[];
  onEdit: (step: number) => void;
}) {
  const { t } = useTranslation();
  const val = (k: string, own: string) => (settings[k]?.locked ? settings[k].value : own);
  const signupText = { invite: t("setupPage.signupInvite"), open: t("setupPage.signupOpen") };
  const mfaText = {
    off: t("setupPage.mfaOff"),
    admins: t("setupPage.mfaAdmins"),
    all: t("setupPage.mfaAll"),
  };
  const names = templates.filter((x) => d.templates.includes(x.id)).map((x) => x.name);
  const groups: { step: number; title: string; rows: [string, ReactNode][] }[] = [
    {
      step: 1,
      title: t("setupPage.steps.account.nav"),
      rows: [[t("common.email"), d.email.trim()]],
    },
    {
      step: 2,
      title: t("setupPage.steps.panel.nav"),
      rows: [
        [
          t("setupPage.panelName"),
          val("panel_name", d.panelName.trim()) || t("authLayout.gamepanel"),
        ],
        [
          t("setupPage.publicAddress"),
          <span className="font-mono text-[12.5px]">
            {val("public_url", d.publicUrl.trim()) || "—"}
          </span>,
        ],
        [t("setupPage.whoCanSignUp"), signupText[val("signup", d.signup) as Signup]],
        [t("setupPage.twoFactor"), mfaText[val("require_mfa", d.mfa) as Mfa]],
      ],
    },
    {
      step: 3,
      title: t("setupPage.steps.games.nav"),
      rows: [[t("setupPage.templates"), names.length ? names.join(", ") : t("setupPage.noneYet")]],
    },
    {
      step: 4,
      title: t("setupPage.steps.node.nav"),
      rows: d.addNode
        ? [
            [t("setupPage.nodeName"), d.nodeName.trim()],
            [
              t("setupPage.ports"),
              <span className="font-mono text-[12.5px]">{`${d.portStart}–${d.portEnd}`}</span>,
            ],
          ]
        : [[t("setupPage.steps.node.nav"), t("setupPage.nodeLater")]],
    },
  ];
  return (
    <div className="space-y-3">
      {groups.map((g) => (
        <section
          key={g.step}
          className="rounded-xl border border-line bg-zinc-900"
          aria-label={g.title}
        >
          <div className="flex items-center justify-between border-b border-line px-4 py-2.5">
            <h2 className="text-sm font-medium text-zinc-200">{g.title}</h2>
            <button type="button" className="link text-xs" onClick={() => onEdit(g.step)}>
              {t("setupPage.edit")}
            </button>
          </div>
          <dl className="divide-y divide-line text-[13px]">
            {g.rows.map(([k, v]) => (
              <div key={k} className="flex justify-between gap-4 px-4 py-2.5">
                <dt className="text-zinc-500">{k}</dt>
                <dd className="min-w-0 truncate text-right text-zinc-200">{v}</dd>
              </div>
            ))}
          </dl>
        </section>
      ))}
    </div>
  );
}
