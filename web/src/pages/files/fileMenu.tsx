import {
  ArchiveRestore,
  Copy,
  Download,
  FileArchive,
  FolderInput,
  KeyRound,
  Pencil,
  Trash2,
} from "lucide-react";
import type { TFunction } from "i18next";
import { api, call } from "../../api/client";
import { isArchive } from "../../lib/files";
import type { FileAction, FileItem } from "./FileDialogs";
import { downloadUrl, type FileRowData } from "./FileRow";
import type { MenuItem } from "./RowMenu";

export const fileItem = (row: FileRowData): FileItem => ({
  name: row.name,
  path: row.path,
  dir: row.dir,
  mode: row.mode,
});

/**
 * The actions a file's menu offers. Without write access only Download is
 * left. `run` performs a request that needs no dialog (copy, extract).
 */
export function fileMenu({
  t,
  uuid,
  row,
  canWrite,
  open,
  run,
}: {
  t: TFunction;
  uuid: string;
  row: FileRowData;
  canWrite: boolean;
  open: (action: FileAction) => void;
  run: (request: () => Promise<unknown>) => void;
}): MenuItem[] {
  const icon = (Icon: typeof Download) => <Icon className="h-4 w-4" aria-hidden />;
  const items: MenuItem[] = [];
  if (!row.dir) {
    items.push({
      label: t("common.download"),
      icon: icon(Download),
      href: downloadUrl(uuid, row.path),
    });
  }
  if (!canWrite) return items;

  const one: [FileItem] = [fileItem(row)];
  const post = (path: "/servers/{uuid}/files/copy" | "/servers/{uuid}/files/decompress") => () =>
    run(() => call(api.POST(path, { params: { path: { uuid } }, body: { path: row.path } })));

  items.push(
    {
      label: t("common.rename"),
      icon: icon(Pencil),
      onSelect: () => open({ kind: "rename", items: one }),
    },
    {
      label: t("fileDialogs.move"),
      icon: icon(FolderInput),
      onSelect: () => open({ kind: "move", items: one }),
    },
    {
      label: t("filesTab.makeCopy"),
      icon: icon(Copy),
      onSelect: post("/servers/{uuid}/files/copy"),
    },
    {
      label: t("filesTab.permissions"),
      icon: icon(KeyRound),
      onSelect: () => open({ kind: "chmod", items: one }),
    },
  );
  if (!row.dir && isArchive(row.name)) {
    items.push({
      label: t("filesTab.extractHere"),
      icon: icon(ArchiveRestore),
      onSelect: post("/servers/{uuid}/files/decompress"),
    });
  } else {
    items.push({
      label: t("filesTab.compress"),
      icon: icon(FileArchive),
      onSelect: () => open({ kind: "compress", items: one }),
    });
  }
  items.push({
    label: t("common.delete"),
    icon: icon(Trash2),
    danger: true,
    onSelect: () => open({ kind: "delete", items: one }),
  });
  return items;
}
