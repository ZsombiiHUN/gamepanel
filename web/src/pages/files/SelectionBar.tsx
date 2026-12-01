import { FileArchive, FolderInput, Trash2, X } from "lucide-react";
import { useTranslation } from "react-i18next";

/** Actions on the selected files, shown while anything is selected. */
export function SelectionBar({
  count,
  canWrite,
  onAction,
  onClear,
}: {
  count: number;
  canWrite: boolean;
  onAction: (kind: "move" | "compress" | "delete") => void;
  onClear: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="toolbar"
      aria-label={t("filesTab.selectedItems")}
      className="flex flex-wrap items-center gap-2 border-t border-line bg-indigo-500/5 px-3.5 py-2 text-sm"
    >
      <span className="mr-1 font-medium">{t("filesTab.selected", { count })}</span>
      {canWrite && (
        <>
          <button type="button" className="btn !min-h-8 !px-3" onClick={() => onAction("move")}>
            <FolderInput className="h-4 w-4" aria-hidden /> {t("filesTab.move")}
          </button>
          <button type="button" className="btn !min-h-8 !px-3" onClick={() => onAction("compress")}>
            <FileArchive className="h-4 w-4" aria-hidden /> {t("filesTab.compress")}
          </button>
          <button
            type="button"
            className="btn btn-danger !min-h-8 !px-3"
            onClick={() => onAction("delete")}
          >
            <Trash2 className="h-4 w-4" aria-hidden /> {t("common.delete")}
          </button>
        </>
      )}
      <button type="button" className="btn btn-ghost !min-h-8 !px-2.5" onClick={onClear}>
        <X className="h-4 w-4" aria-hidden /> {t("filesTab.clearSelection")}
      </button>
    </div>
  );
}
