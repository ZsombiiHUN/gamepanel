import type { ReactNode } from "react";
import { Check, Gamepad2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { STEPS } from "./model";

/** The step rail on the left (a bar on phones) and the content on the right. */
export function Frame({
  step,
  reached,
  onJump,
  panelName,
  children,
}: {
  step: number;
  reached: number;
  onJump: (i: number) => void;
  panelName: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div className="min-h-screen lg:grid lg:grid-cols-[300px_minmax(0,1fr)]">
      <aside className="border-b border-line bg-side lg:sticky lg:top-0 lg:h-screen lg:border-r lg:border-b-0">
        <div className="flex h-full flex-col gap-8 px-6 py-6 lg:px-7 lg:py-9">
          <div className="flex items-center gap-2.5 text-zinc-100">
            <Gamepad2 className="h-5 w-5 text-indigo-300" aria-hidden />
            <span className="h-display truncate text-lg">{panelName}</span>
          </div>
          <div className="lg:hidden" aria-hidden>
            <div className="h-1 overflow-hidden rounded-full bg-zinc-800">
              <div
                className="h-full rounded-full bg-zinc-100 transition-all"
                style={{ width: `${((step + 1) / STEPS.length) * 100}%` }}
              />
            </div>
          </div>
          <nav aria-label={t("setupPage.setupSteps")} className="hidden lg:block">
            <ol className="relative space-y-1">
              {STEPS.map((s, i) => {
                const state = i === step ? "current" : i < step || i <= reached ? "done" : "todo";
                // Going back to the code step after unlocking would ask for it again for nothing.
                const canJump = i !== step && i <= reached && i > 0 && step > 0;
                const body = (
                  <>
                    <span
                      className={`grid h-6 w-6 shrink-0 place-items-center rounded-full border font-mono text-[11px] ${
                        state === "current"
                          ? "border-zinc-100 bg-zinc-100 text-zinc-950"
                          : state === "done"
                            ? "border-good-dim bg-good-bg text-good-text"
                            : "border-line-strong text-zinc-500"
                      }`}
                    >
                      {state === "done" && i < step ? (
                        <Check className="h-3.5 w-3.5" aria-hidden />
                      ) : (
                        i + 1
                      )}
                    </span>
                    <span className="min-w-0">
                      <span
                        className={`block text-sm ${state === "current" ? "font-medium text-zinc-100" : "text-zinc-400"}`}
                      >
                        {t(`setupPage.steps.${s}.nav`)}
                      </span>
                      <span className="block truncate text-xs text-zinc-500">
                        {t(`setupPage.steps.${s}.caption`)}
                      </span>
                    </span>
                  </>
                );
                return (
                  <li key={s}>
                    {canJump ? (
                      <button
                        type="button"
                        onClick={() => onJump(i)}
                        className="flex w-full items-start gap-3 rounded-lg px-2 py-2 text-left hover:bg-row-hover"
                      >
                        {body}
                      </button>
                    ) : (
                      <div
                        className="flex items-start gap-3 px-2 py-2"
                        aria-current={state === "current" ? "step" : undefined}
                      >
                        {body}
                      </div>
                    )}
                  </li>
                );
              })}
            </ol>
          </nav>
          <p className="mt-auto hidden text-xs leading-relaxed text-zinc-500 lg:block">
            {t("setupPage.railFooter")}
          </p>
        </div>
      </aside>
      <main className="px-5 py-10 sm:px-10 lg:px-16 lg:py-16">
        <div className="mx-auto w-full max-w-xl">{children}</div>
      </main>
    </div>
  );
}
