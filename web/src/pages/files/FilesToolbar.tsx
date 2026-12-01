import { useRef } from "react";
import {
  FilePlus,
  FolderInput,
  FolderPlus,
  Link2,
  Plug,
  Upload,
  type LucideIcon,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { pickedFiles, type DroppedFile } from "../../lib/files";
import type { FileAction } from "./FileDialogs";

/** Upload and create buttons (with write access) and the SFTP button. */
export function FilesToolbar({
  dir,
  canWrite,
  onUpload,
  onAction,
  onSftp,
}: {
  dir: string;
  canWrite: boolean;
  onUpload: (files: DroppedFile[]) => void;
  onAction: (action: FileAction) => void;
  onSftp: () => void;
}) {
  const { t } = useTranslation();
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const picked = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files) onUpload(pickedFiles(e.target.files));
    e.target.value = "";
  };

  return (
    <div className="flex flex-wrap items-center gap-2">
      {canWrite && (
        <>
          <button
            type="button"
            className="btn btn-primary"
            aria-label={t("filesTab.uploadFiles")}
            onClick={() => fileInput.current?.click()}
          >
            <Upload className="h-4 w-4" aria-hidden />
            {/* Short label on phones so the toolbar stays on one line. */}
            <span className="sm:hidden">{t("filesTab.upload")}</span>
            <span className="hidden sm:inline">{t("filesTab.uploadFiles")}</span>
          </button>
          {/* Secondary actions keep their names for screen readers but show only icons on phones. */}
          <IconAction
            icon={FolderInput}
            label={t("filesTab.uploadFolder")}
            onClick={() => folderInput.current?.click()}
          />
          <IconAction
            icon={FolderPlus}
            label={t("filesTab.newFolder")}
            onClick={() => onAction({ kind: "newFolder", dir })}
          />
          <IconAction
            icon={FilePlus}
            label={t("filesTab.newFile")}
            onClick={() => onAction({ kind: "newFile", dir })}
          />
          <IconAction
            icon={Link2}
            label={t("filesTab.fromUrl")}
            title={t("filesTab.downloadFromAUrl")}
            onClick={() => onAction({ kind: "pull", dir })}
          />
          <input ref={fileInput} type="file" multiple hidden onChange={picked} />
          {/* webkitdirectory is not in React's types; every current browser supports it. */}
          <input
            ref={folderInput}
            type="file"
            multiple
            hidden
            {...{ webkitdirectory: "" }}
            onChange={picked}
          />
        </>
      )}
      <button
        type="button"
        className="btn btn-ghost !px-3 sm:ml-auto sm:!px-4"
        aria-label={t("filesTab.connectWithSftp")}
        title={t("filesTab.openTheseFilesInAn")}
        onClick={onSftp}
      >
        <Plug className="h-4 w-4" aria-hidden />
        <span className="hidden sm:inline">{t("filesTab.sftp")}</span>
      </button>
    </div>
  );
}

/** A secondary toolbar button: icon only on phones, icon and label from sm up. */
function IconAction({
  icon: Icon,
  label,
  title,
  onClick,
}: {
  icon: LucideIcon;
  label: string;
  title?: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      className="btn !px-3"
      aria-label={label}
      title={title ?? label}
      onClick={onClick}
    >
      <Icon className="h-4 w-4" aria-hidden />
      <span className="hidden sm:inline">{label}</span>
    </button>
  );
}
