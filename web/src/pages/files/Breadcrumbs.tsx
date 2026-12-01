import { ChevronRight, Home } from "lucide-react";
import { useTranslation } from "react-i18next";

/** The path to the open folder; every folder but the last is a link. */
export function Breadcrumbs({
  dir,
  onNavigate,
}: {
  dir: string;
  onNavigate: (dir: string) => void;
}) {
  const { t } = useTranslation();
  const parts = dir.split("/").filter(Boolean);
  return (
    <nav
      aria-label={t("filesTab.breadcrumb")}
      className="flex flex-wrap items-center gap-1 text-sm"
    >
      <button
        type="button"
        className="inline-flex h-8 w-8 items-center justify-center rounded-md text-zinc-200 hover:bg-row-hover focus-visible:outline-2 focus-visible:outline-indigo-500"
        onClick={() => onNavigate("/")}
        aria-label={t("filesTab.rootFolder")}
      >
        <Home className="h-4 w-4" aria-hidden />
      </button>
      {parts.map((part, index) => {
        const path = "/" + parts.slice(0, index + 1).join("/");
        return (
          <span key={path} className="flex items-center gap-1">
            <ChevronRight className="h-3 w-3 text-zinc-600" aria-hidden />
            {index === parts.length - 1 ? (
              <span aria-current="page" className="font-medium">
                {part}
              </span>
            ) : (
              <button type="button" className="link" onClick={() => onNavigate(path)}>
                {part}
              </button>
            )}
          </span>
        );
      })}
    </nav>
  );
}
