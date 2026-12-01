import { Download, File as FileIcon, FileArchive, Folder } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { components } from "../../api/client";
import { isArchive, modeString } from "../../lib/files";
import { formatBytes } from "../../lib/format";
import { RowMenu, type MenuItem } from "./RowMenu";

type FileInfo = components["schemas"]["FileInfo"];

/** A listed file: the folder listing's entries and search hits share this shape. */
export type FileRowData = FileInfo & {
  path: string;
  /** The folder a search hit is in; empty in a plain listing. */
  parent: string;
};

export const downloadUrl = (uuid: string, path: string) =>
  `/api/servers/${uuid}/files/download?path=${encodeURIComponent(path)}`;

const iconButton =
  "inline-flex h-8 w-8 items-center justify-center rounded-md text-zinc-400 hover:bg-row-hover hover:text-zinc-100 focus-visible:outline-2 focus-visible:outline-indigo-500";

export function FileRow({
  uuid,
  file,
  index,
  selected,
  menu,
  measure,
  onToggle,
  onOpen,
}: {
  uuid: string;
  file: FileRowData;
  /** Position in the full list, for the virtual scroller. */
  index: number;
  selected: boolean;
  menu: MenuItem[];
  measure?: (el: Element | null) => void;
  onToggle: () => void;
  onOpen: () => void;
}) {
  const { t } = useTranslation();
  const name = file.path.slice(1);
  return (
    <tr
      ref={measure}
      data-index={index}
      className={`group border-t border-line hover:bg-row-hover ${selected ? "bg-indigo-500/5" : ""}`}
    >
      <td className="py-2.5 pl-4">
        <input
          type="checkbox"
          className="h-4 w-4 accent-indigo-500"
          aria-label={t("filesTab.select", { name })}
          checked={selected}
          onChange={onToggle}
        />
      </td>
      <td className="px-2 py-2.5">
        <button
          type="button"
          className="inline-flex items-center gap-3 rounded text-left text-[14.5px] text-zinc-100 focus-visible:outline-2 focus-visible:outline-indigo-500"
          onClick={onOpen}
        >
          <FileKindIcon file={file} />
          <span className="break-all">
            {file.name}
            {file.parent && (
              <span className="ml-2 font-mono text-xs text-zinc-500">
                <span className="sr-only">{t("filesTab.in")} </span>
                {file.parent}
              </span>
            )}
          </span>
        </button>
      </td>
      <td className="px-3 py-2.5 font-mono text-[12.5px] text-zinc-400">
        {file.dir ? "-" : formatBytes(file.size)}
      </td>
      <td className="hidden px-3 py-2.5 font-mono text-[12.5px] text-zinc-500 md:table-cell">
        {file.mode ? modeString(file.mode) : "-"}
      </td>
      <td className="hidden px-3 py-2.5 text-[13px] text-zinc-400 sm:table-cell">
        {file.mod_unix ? new Date(file.mod_unix * 1000).toLocaleString() : "-"}
      </td>
      <td className="px-3 py-2.5 text-right">
        <span className="inline-flex items-center gap-0.5">
          {!file.dir && (
            <a
              href={downloadUrl(uuid, file.path)}
              download
              className={`${iconButton} opacity-60 hover:opacity-100 focus-visible:opacity-100 group-hover:opacity-100`}
              aria-label={t("filesTab.downloadName", { name })}
            >
              <Download className="h-4 w-4" aria-hidden />
            </a>
          )}
          <RowMenu label={t("filesTab.actionsFor", { name })} items={menu} />
        </span>
      </td>
    </tr>
  );
}

function FileKindIcon({ file }: { file: FileRowData }) {
  const size = "h-[17px] w-[17px] shrink-0";
  if (file.dir) return <Folder className={`${size} text-indigo-400`} aria-hidden />;
  if (isArchive(file.name)) return <FileArchive className={`${size} text-warn-text`} aria-hidden />;
  return <FileIcon className={`${size} text-zinc-500`} aria-hidden />;
}
