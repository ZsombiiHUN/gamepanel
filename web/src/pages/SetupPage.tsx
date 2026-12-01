import { useMemo, useRef, useState, type SubmitEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { ArrowLeft, ArrowRight, Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, call } from "../api/client";
import { invalidates, keys, setupQuery } from "../api/queries";
import { PasswordField } from "../components/AuthFields";
import { ErrorBox, Field, Spinner } from "../components/ui";
import { Done } from "./setup/Done";
import { Frame } from "./setup/Frame";
import {
  finishSetup,
  formatCode,
  MFAS,
  STEPS,
  type Draft,
  type Finished,
  type SetDraft,
  type SettingMap,
  type StepId,
  type Template,
} from "./setup/model";
import { GamesStep, NodeStep, PanelStep, ReviewStep, UnlockStep } from "./setup/steps";

/** The page every visitor of a panel without accounts lands on. */
export function SetupPage() {
  const state = useQuery(setupQuery);

  if (state.isPending) {
    return (
      <div className="grid min-h-screen place-items-center">
        <Spinner />
      </div>
    );
  }
  if (state.isError) {
    return (
      <div className="mx-auto max-w-md px-6 pt-24">
        <ErrorBox error={state.error} />
      </div>
    );
  }
  if (!state.data.needed) {
    return <SetupClosed />;
  }
  const settings = Object.fromEntries(state.data.settings.map((s) => [s.key, s]));
  return <Wizard settings={settings} templates={state.data.templates} />;
}

function SetupClosed() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  return (
    <div className="mx-auto max-w-md space-y-4 px-6 pt-24">
      <h1 className="h-display text-2xl">{t("setupPage.alreadySetUp")}</h1>
      <p className="text-sm text-zinc-400">{t("setupPage.alreadySetUpText")}</p>
      <button
        type="button"
        className="btn btn-primary"
        onClick={() => void navigate({ to: "/login" })}
      >
        {t("common.signIn")}
      </button>
    </div>
  );
}

function Wizard({ settings, templates }: { settings: SettingMap; templates: Template[] }) {
  const { t } = useTranslation();
  const [step, setStep] = useState(0);
  const [reached, setReached] = useState(0);
  const [done, setDone] = useState<Finished | null>(null);
  const [localError, setLocalError] = useState("");
  const heading = useRef<HTMLHeadingElement>(null);
  const locked = useMemo(
    () => new Set(Object.values(settings).flatMap((s) => (s?.locked ? [s.key] : []))),
    [settings],
  );

  const [d, setD] = useState<Draft>(() => ({
    code: "",
    email: "",
    password: "",
    confirm: "",
    panelName: settings.panel_name?.value ?? "",
    publicUrl: settings.public_url?.value || window.location.origin,
    signup: settings.signup?.value === "open" ? "open" : "invite",
    mfa: MFAS.find((m) => m === settings.require_mfa?.value) ?? "admins",
    templates: templates.filter((x) => x.name === "Paper").map((x) => x.id),
    addNode: true,
    nodeName: "local",
    portStart: "25565",
    portEnd: "25665",
    memoryGb: "",
    diskGb: "",
  }));
  const set: SetDraft = (k, v) => setD((p) => ({ ...p, [k]: v }));

  const go = (i: number) => {
    setLocalError("");
    setStep(i);
    setReached((r) => Math.max(r, i));
    // Move focus to the new step's heading, so screen readers announce it.
    requestAnimationFrame(() => heading.current?.focus());
  };

  const check = useMutation({
    mutationFn: () => call(api.POST("/setup/check", { body: { code: d.code } })),
    onSuccess: () => go(1),
  });
  const finish = useMutation({
    mutationFn: () => finishSetup(d, locked),
    // Signed in now, and the panel has a name: the rest of the app must look again.
    meta: invalidates(keys.me, keys.authOptions),
    onSuccess: (r) => setDone(r),
  });

  const id: StepId = STEPS[step] ?? "review";
  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    setLocalError("");
    if (id === "unlock") {
      check.mutate();
    } else if (id === "account" && d.password !== d.confirm) {
      setLocalError(t("setupPage.passwordsDoNotMatch"));
    } else if (id === "node" && d.addNode && Number(d.portEnd) < Number(d.portStart)) {
      setLocalError(t("setupPage.portsOutOfOrder"));
    } else if (id === "review") {
      finish.mutate();
    } else {
      go(step + 1);
    }
  };

  const panelName = d.panelName.trim() || t("authLayout.gamepanel");

  if (done)
    return (
      <Done
        result={done}
        panelName={panelName}
        mfa={locked.has("require_mfa") ? (settings.require_mfa?.value ?? d.mfa) : d.mfa}
      />
    );

  const busy = check.isPending || finish.isPending;
  const error =
    localError || (id === "unlock" ? check.error : id === "review" ? finish.error : null);

  return (
    <Frame step={step} reached={reached} onJump={go} panelName={panelName}>
      <form
        onSubmit={submit}
        className="space-y-8"
        aria-labelledby="setup-step-title"
        noValidate={id === "games"}
      >
        <header className="space-y-2">
          <p className="font-mono text-xs tracking-wider text-zinc-500 uppercase">
            {t("setupPage.stepOf", { n: step + 1, total: STEPS.length })}
          </p>
          <h1
            id="setup-step-title"
            ref={heading}
            tabIndex={-1}
            className="h-display text-3xl outline-none"
          >
            {t(`setupPage.steps.${id}.title`)}
          </h1>
          <p className="max-w-lg text-sm text-zinc-400">{t(`setupPage.steps.${id}.lead`)}</p>
        </header>

        {typeof error === "string" ? (
          error && (
            <p
              role="alert"
              className="rounded-lg border border-bad/30 bg-bad-bg px-3 py-2.5 text-sm text-bad-text"
            >
              {error}
            </p>
          )
        ) : (
          <ErrorBox error={error} />
        )}

        {id === "unlock" && (
          <UnlockStep code={d.code} onChange={(v) => set("code", formatCode(v))} />
        )}
        {id === "account" && (
          <div className="space-y-4">
            <Field label={t("common.email")} hint={t("setupPage.emailHint")}>
              {(fid) => (
                <input
                  id={fid}
                  className="input"
                  type="email"
                  autoComplete="username"
                  required
                  autoFocus
                  value={d.email}
                  onChange={(e) => set("email", e.target.value)}
                />
              )}
            </Field>
            <PasswordField
              label={t("common.password")}
              kind="new"
              hint={t("setupPage.passwordHint")}
              value={d.password}
              onChange={(v) => set("password", v)}
            />
            <PasswordField
              label={t("setupPage.confirmPassword")}
              kind="new"
              value={d.confirm}
              invalid={!!d.confirm && d.confirm !== d.password}
              onChange={(v) => set("confirm", v)}
            />
          </div>
        )}
        {id === "panel" && <PanelStep d={d} set={set} settings={settings} />}
        {id === "games" && (
          <GamesStep
            templates={templates}
            chosen={d.templates}
            onChange={(v) => set("templates", v)}
          />
        )}
        {id === "node" && <NodeStep d={d} set={set} />}
        {id === "review" && (
          <ReviewStep d={d} settings={settings} templates={templates} onEdit={go} />
        )}

        <div className="flex items-center justify-between gap-3 border-t border-line pt-6">
          {step > 0 ? (
            <button
              type="button"
              className="btn btn-ghost"
              onClick={() => go(step - 1)}
              disabled={busy}
            >
              <ArrowLeft className="h-4 w-4" aria-hidden /> {t("setupPage.back")}
            </button>
          ) : (
            <span />
          )}
          <button
            type="submit"
            className="btn btn-primary"
            disabled={busy || (id === "unlock" && d.code.length < 14)}
          >
            {busy && <Loader2 className="h-4 w-4 animate-spin" aria-hidden />}
            {id === "review"
              ? t("setupPage.finishSetup")
              : id === "unlock"
                ? t("setupPage.unlock")
                : t("setupPage.continue")}
            {!busy && id !== "review" && <ArrowRight className="h-4 w-4" aria-hidden />}
          </button>
        </div>
      </form>
    </Frame>
  );
}
