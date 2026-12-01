import { useState } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import { useTranslation } from "react-i18next";
import { dirQuery, invalidatesAlways, keys, serverQuery } from "../api/queries";
import { SearchInput } from "../components/SearchInput";
import { ErrorBox, Spinner } from "../components/ui";
import { useDebouncedValue } from "../hooks/useDebouncedValue";
import { useFileSearch } from "../hooks/useFileSearch";
import { useSearchText } from "../hooks/useSearchText";
import { useUploads } from "../hooks/useUploads";
import { useVirtualRows } from "../hooks/useVirtualRows";
import { droppedFiles } from "../lib/files";
import { joinPath, parentPath } from "../lib/format";
import { FileEditor } from "./FileEditor";
import { Breadcrumbs } from "./files/Breadcrumbs";
import { FileDialogs, type FileAction } from "./files/FileDialogs";
import { fileItem, fileMenu } from "./files/fileMenu";
import { FileRow, type FileRowData } from "./files/FileRow";
import { FilesToolbar } from "./files/FilesToolbar";
import { SelectionBar } from "./files/SelectionBar";
import { UploadPanel } from "./files/UploadPanel";
import { SftpDialog } from "./server/SftpConnect";

export function FilesTab({ uuid }: { uuid: string }) {
  const { t } = useTranslation();
  // The folder and the search live in the address, so a folder can be linked to and Back goes up.
  const { dir = "/", q: urlQuery } = useSearch({ from: "/app/servers/$uuid" });
  const navigate = useNavigate({ from: "/servers/$uuid" });
  const setDir = (next: string) => {
    setSelected(new Set());
    void navigate({
      search: (prev) => ({ ...prev, dir: next === "/" ? undefined : next, q: undefined }),
    });
  };
  const [q, setQ] = useSearchText(
    urlQuery,
    (text) =>
      void navigate({ search: (prev) => ({ ...prev, q: text || undefined }), replace: true }),
    250,
  );
  const server = useQuery(serverQuery(uuid));
  const canWrite = !!server.data?.permissions.includes("files.write");

  const [openFile, setOpenFile] = useState<string | null>(null);
  const [action, setAction] = useState<FileAction | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [dragging, setDragging] = useState(false);
  const [sftpOpen, setSftpOpen] = useState(false);
  const uploads = useUploads(uuid);

  const list = useQuery(dirQuery(uuid, dir));
  // Searching looks through every folder below the current one, not just this folder.
  const needle = q.trim();
  const settled = useDebouncedValue(needle, 250);
  const search = useFileSearch(uuid, dir, settled);
  const found = needle !== "" && needle === settled ? search.data : undefined;
  const searching = needle !== "" && !found && !search.isError;

  const quick = useMutation({
    mutationFn: (fn: () => Promise<unknown>) => fn(),
    meta: invalidatesAlways(keys.files(uuid)),
  });

  const entries = [...(list.data ?? [])].sort(
    (a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name),
  );
  const rows: FileRowData[] = needle
    ? (found?.hits ?? []).map((hit) => ({
        ...hit,
        mode: hit.mode ?? 0,
        parent: parentPath(hit.path),
      }))
    : entries.map((entry) => ({ ...entry, path: joinPath(dir, entry.name), parent: "" }));
  // Big folders (a world's region files, a mod pack) render only the rows near the viewport.
  const { anchor: bodyRef, measure: measureRow, ...virtual } = useVirtualRows(rows.length);

  if (openFile) {
    return (
      <FileEditor
        uuid={uuid}
        path={openFile}
        onClose={() => setOpenFile(null)}
        onDeleted={() => setOpenFile(null)}
      />
    );
  }

  const open = (file: { dir: boolean; path: string }) => {
    if (file.dir) {
      setQ("");
      setDir(file.path);
    } else setOpenFile(file.path);
  };
  const chosen = rows.filter((row) => selected.has(row.path));
  const toggle = (path: string) =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  const allChosen = rows.length > 0 && chosen.length === rows.length;
  const menu = (row: FileRowData) =>
    fileMenu({ t, uuid, row, canWrite, open: setAction, run: (request) => quick.mutate(request) });

  const onDrop = async (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(false);
    if (!canWrite) return;
    const files = await droppedFiles(e.dataTransfer);
    if (files.length) uploads.add(dir, files);
  };
  const hasFiles = (e: React.DragEvent) => [...e.dataTransfer.types].includes("Files");

  return (
    <div className="space-y-3">
      <FilesToolbar
        dir={dir}
        canWrite={canWrite}
        onUpload={(files) => uploads.add(dir, files)}
        onAction={setAction}
        onSftp={() => setSftpOpen(true)}
      />
      <SftpDialog
        open={sftpOpen}
        uuid={uuid}
        serverName={server.data?.name ?? ""}
        onClose={() => setSftpOpen(false)}
      />

      <UploadPanel items={uploads.items} onCancel={uploads.cancel} onClear={uploads.clear} />

      <section
        className={`relative overflow-hidden rounded-xl border bg-zinc-900 ${dragging ? "border-indigo-500" : "border-line"}`}
        onDragOver={(e) => {
          if (canWrite && hasFiles(e)) {
            e.preventDefault();
            setDragging(true);
          }
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node)) setDragging(false);
        }}
        onDrop={(e) => void onDrop(e)}
      >
        {dragging && (
          <div className="pointer-events-none absolute inset-0 z-20 grid place-content-center bg-indigo-500/10 text-sm font-medium text-zinc-100">
            {t("filesTab.dropToUpload", { dir })}
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-2.5">
          <Breadcrumbs dir={dir} onNavigate={setDir} />
          <SearchInput
            label={t("filesTab.searchFiles")}
            placeholder={
              dir === "/" ? t("filesTab.searchAllFiles") : t("filesTab.searchInThisFolder")
            }
            value={q}
            onChange={setQ}
          />
        </div>

        {chosen.length > 0 && (
          <SelectionBar
            count={chosen.length}
            canWrite={canWrite}
            onAction={(kind) => setAction({ kind, items: chosen.map(fileItem) })}
            onClear={() => setSelected(new Set())}
          />
        )}

        {list.isPending && (
          <div className="px-4 py-3">
            <Spinner />
          </div>
        )}
        {needle && searching && (
          <div className="px-4 py-3" role="status">
            <Spinner
              label={dir === "/" ? t("filesTab.searchingAll") : t("filesTab.searchingIn", { dir })}
            />
          </div>
        )}
        {list.error ? (
          <div className="px-4 pb-3">
            <ErrorBox error={list.error} />
          </div>
        ) : null}
        {quick.error ? (
          <div className="px-4 pb-3">
            <ErrorBox error={quick.error} />
          </div>
        ) : null}

        {list.data && (
          <div
            className="relative overflow-x-auto"
            tabIndex={0}
            role="region"
            aria-label={t("filesTab.files")}
          >
            <table className="w-full text-sm sm:min-w-[620px]">
              <caption className="sr-only">{t("filesTab.filesIn", { dir })}</caption>
              <thead className="bg-thead text-left text-[12.5px] text-zinc-500">
                <tr>
                  <th scope="col" className="w-10 py-2.5 pl-4">
                    <input
                      type="checkbox"
                      className="h-4 w-4 accent-indigo-500"
                      aria-label={t("filesTab.selectAll")}
                      checked={allChosen}
                      ref={(el) => {
                        if (el) el.indeterminate = chosen.length > 0 && !allChosen;
                      }}
                      onChange={() =>
                        setSelected(allChosen ? new Set() : new Set(rows.map((r) => r.path)))
                      }
                      disabled={rows.length === 0}
                    />
                  </th>
                  <th scope="col" className="px-2 py-2.5 font-medium">
                    {t("common.name")}
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium">
                    {t("common.size")}
                  </th>
                  <th scope="col" className="hidden px-3 py-2.5 font-medium md:table-cell">
                    {t("filesTab.permissions")}
                  </th>
                  <th scope="col" className="hidden px-3 py-2.5 font-medium sm:table-cell">
                    {t("filesTab.modified")}
                  </th>
                  <th scope="col" className="px-3 py-2.5">
                    <span className="sr-only">{t("common.actions")}</span>
                  </th>
                </tr>
              </thead>
              <tbody ref={bodyRef}>
                {dir !== "/" && !needle && (
                  <tr className="border-t border-line">
                    <td />
                    <td className="px-2 py-2.5" colSpan={5}>
                      <button
                        type="button"
                        className="link inline-flex items-center gap-2"
                        onClick={() => setDir(parentPath(dir))}
                      >
                        <ArrowLeft className="h-4 w-4" aria-hidden />{" "}
                        {t("filesTab.parentDirectory")}
                      </button>
                    </td>
                  </tr>
                )}
                {rows.length === 0 && !(needle && searching) && (
                  <tr className="border-t border-line">
                    <td />
                    <td className="px-2 py-4 text-zinc-500" colSpan={5}>
                      {needle
                        ? dir === "/"
                          ? t("filesTab.noMatchAnywhere", { needle })
                          : t("filesTab.noMatchIn", { needle, dir })
                        : canWrite
                          ? t("filesTab.emptyDirectoryDropFilesHere")
                          : t("filesTab.emptyDirectory")}
                    </td>
                  </tr>
                )}
                {virtual.top > 0 && <tr aria-hidden style={{ height: virtual.top }} />}
                {virtual.indexes.map((index) => {
                  const row = rows[index];
                  if (!row) return null;
                  return (
                    <FileRow
                      key={row.path}
                      uuid={uuid}
                      file={row}
                      index={index}
                      selected={selected.has(row.path)}
                      menu={menu(row)}
                      measure={measureRow}
                      onToggle={() => toggle(row.path)}
                      onOpen={() => open(row)}
                    />
                  );
                })}
                {virtual.bottom > 0 && <tr aria-hidden style={{ height: virtual.bottom }} />}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <p className="text-[12.5px] text-zinc-500" aria-live="polite">
        {needle
          ? t("filesTab.searchStatus", {
              status: found
                ? t("filesTab.matches", { count: found.hits.length })
                : t("filesTab.searching"),
              truncated: found?.truncated
                ? ` ${t("filesTab.stoppedEarly", { scanned: found.scanned })}`
                : "",
            })
          : canWrite
            ? t("filesTab.footerWrite", { count: entries.length })
            : t("filesTab.footerRead", { count: entries.length })}
      </p>

      <FileDialogs
        uuid={uuid}
        action={action}
        onClose={() => {
          setAction(null);
          setSelected(new Set());
        }}
        onOpenFile={setOpenFile}
      />
    </div>
  );
}
