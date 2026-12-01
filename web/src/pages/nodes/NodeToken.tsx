import { useTranslation } from "react-i18next";
import { CopyButton } from "../../components/ui";

/** A new node's token, shown once, with the line to paste into the daemon's environment. */
export function NodeToken({
  name,
  token,
  onDismiss,
}: {
  name: string;
  token: string;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();
  const envLine = `GAMEPANEL_NODE_TOKEN=${token}`;
  return (
    <section
      role="alert"
      aria-labelledby="token-h"
      className="rounded-xl border border-warn/30 bg-warn-bg p-5"
    >
      <h2 id="token-h" className="text-[15px] font-semibold text-warn-text">
        {t("nodesPage.created", { name })}
      </h2>
      <p className="mt-1 text-sm text-warn-text">{t("nodesPage.itIsShownOnlyOnce")}</p>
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
        <CopyButton text={token} label={t("nodesPage.copyTokenOnly")} />
        <button type="button" className="btn btn-ghost" onClick={onDismiss}>
          {t("nodesPage.dismiss")}
        </button>
      </div>
    </section>
  );
}
