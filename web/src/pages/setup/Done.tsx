import type { ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";
import { ArrowRight, Check, Gamepad2, KeyRound, PartyPopper, Server } from "lucide-react";
import { useTranslation } from "react-i18next";
import { CopyButton } from "../../components/ui";
import { Frame } from "./Frame";
import { STEPS, type Finished } from "./model";

export function Done({
  result,
  panelName,
  mfa,
}: {
  result: Finished;
  panelName: string;
  mfa: string;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const envLine = result.node_token ? `GAMEPANEL_NODE_TOKEN=${result.node_token}` : "";
  const mfaNext = mfa === "all" || mfa === "admins";
  return (
    <Frame
      step={STEPS.length}
      reached={STEPS.length}
      onJump={() => undefined}
      panelName={panelName}
    >
      <div className="space-y-8">
        <header className="space-y-3">
          <span className="grid h-11 w-11 place-items-center rounded-xl bg-good-bg text-good-text">
            <PartyPopper className="h-5 w-5" aria-hidden />
          </span>
          <h1 className="h-display text-3xl">{t("setupPage.doneTitle", { name: panelName })}</h1>
          <p className="max-w-lg text-sm text-zinc-400">
            {t("setupPage.doneLead", { email: result.user.email })}
          </p>
        </header>

        {result.node && (
          <section
            aria-labelledby="node-token-h"
            className="rounded-xl border border-warn/30 bg-warn-bg p-5"
          >
            <h2
              id="node-token-h"
              className="flex items-center gap-2 text-[15px] font-semibold text-warn-text"
            >
              <Server className="h-4 w-4" aria-hidden />{" "}
              {t("setupPage.connectNode", { name: result.node.name })}
            </h2>
            <p className="mt-1 text-sm text-warn-text">{t("setupPage.connectNodeText")}</p>
            <pre
              tabIndex={0}
              role="region"
              aria-label={t("nodesPage.daemonEnvironment")}
              className="mt-3 overflow-x-auto rounded-lg border border-line bg-well p-3 font-mono text-[13px] text-good-text select-all"
            >
              <code>{envLine}</code>
            </pre>
            <div className="mt-3 flex flex-wrap gap-2">
              <CopyButton text={envLine} label={t("nodesPage.copyEnvLine")} />
            </div>
          </section>
        )}

        <ol className="space-y-3 text-sm">
          {result.templates.length > 0 && (
            <NextItem icon={<Check className="h-4 w-4" aria-hidden />} done>
              {t("setupPage.installedTemplates", { names: result.templates.join(", ") })}
            </NextItem>
          )}
          {mfaNext && (
            <NextItem icon={<KeyRound className="h-4 w-4" aria-hidden />}>
              {t("setupPage.nextMfa")}
            </NextItem>
          )}
          <NextItem icon={<Gamepad2 className="h-4 w-4" aria-hidden />}>
            {t("setupPage.nextServer")}
          </NextItem>
        </ol>

        <button
          type="button"
          className="btn btn-primary"
          onClick={() => void navigate({ to: mfaNext ? "/account" : "/" })}
        >
          {mfaNext ? t("setupPage.secureAccount") : t("setupPage.openPanel")}{" "}
          <ArrowRight className="h-4 w-4" aria-hidden />
        </button>
      </div>
    </Frame>
  );
}

function NextItem({
  icon,
  children,
  done = false,
}: {
  icon: ReactNode;
  children: ReactNode;
  done?: boolean;
}) {
  return (
    <li className="flex items-start gap-3">
      <span
        className={`mt-0.5 grid h-7 w-7 shrink-0 place-items-center rounded-lg ${done ? "bg-good-bg text-good-text" : "bg-chip text-zinc-300"}`}
      >
        {icon}
      </span>
      <span className="pt-1 text-zinc-300">{children}</span>
    </li>
  );
}
