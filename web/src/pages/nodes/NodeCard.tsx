import { HardDrive, Settings2, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { components } from "../../api/client";
import { Meter, Pill, ServerIcon } from "../../components/ui";
import { NodeSettings } from "./NodeSettings";
import { UnknownServers } from "./UnknownServers";

type NodeView = components["schemas"]["NodeView"];

const percent = (used: number, cap: number) => (cap > 0 ? (used / cap) * 100 : null);
const megabytes = (mb: number) =>
  mb >= 1024 ? `${(mb / 1024).toFixed(mb % 1024 ? 1 : 0)} GB` : `${mb} MB`;

export function NodeCard({
  node,
  locationName,
  servers,
  settingsOpen,
  onToggleSettings,
  onDelete,
}: {
  node: NodeView;
  /** Shown when the node is in a location. */
  locationName: string | null;
  servers: { uuid: string; name: string }[];
  settingsOpen: boolean;
  onToggleSettings: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  const usage = (used: number, cap: number) =>
    cap
      ? `${megabytes(used)} / ${megabytes(cap)}`
      : t("nodesPage.noCap", { used: megabytes(used) });

  return (
    <li
      className={`flex flex-col rounded-xl border bg-zinc-900 p-4 ${node.online ? "border-line" : "border-bad/30"}`}
    >
      <div className="flex items-start gap-3">
        <div className="grid h-9 w-9 shrink-0 place-content-center rounded-lg border border-line bg-thead text-zinc-400">
          <HardDrive className="h-4 w-4" aria-hidden />
        </div>
        <div className="min-w-0 flex-1">
          <h2 className="flex items-center gap-2.5 truncate text-[14.5px] font-semibold text-zinc-100">
            <span className="truncate">
              {node.name} <span className="font-normal text-zinc-500">#{node.id}</span>
            </span>
            <Pill tone={node.online ? "good" : "bad"}>
              <span
                className={`h-1.5 w-1.5 rounded-full ${node.online ? "bg-good" : "bg-bad"}`}
                aria-hidden
              />
              {node.online ? t("common.online") : t("common.offline")}
              <span className="sr-only"> {t("nodesPage.daemon")}</span>
            </Pill>
          </h2>
          <div className="mt-0.5 flex flex-wrap items-center gap-x-2 font-mono text-[12px] text-zinc-500">
            {locationName && (
              <>
                <span>{t("nodesPage.inLocation", { location: locationName })}</span>
                <span aria-hidden>·</span>
              </>
            )}
            <span className="font-mono">
              {t("nodesPage.ports", { from: node.port_start, to: node.port_end })}
            </span>
            <span aria-hidden>·</span>
            <span title={t("nodesPage.whereSftpClientsConnect")}>
              {t("nodesPage.sftp")}{" "}
              <span className="font-mono">
                {node.sftp_host || t("nodesPage.panelHost")}
                {node.sftp_port ? t("nodesPage.sftpPort", { sftp_port: node.sftp_port }) : ""}
              </span>
            </span>
          </div>
        </div>
        <button
          type="button"
          className="btn btn-ghost !min-h-8 !px-2"
          aria-expanded={settingsOpen}
          aria-label={t("nodesPage.settingsOfName", { name: node.name })}
          title={t("nodesPage.capacityAndSftpAddress")}
          onClick={onToggleSettings}
        >
          <Settings2 className="h-4 w-4" aria-hidden />
        </button>
        <button
          type="button"
          className="btn btn-ghost !min-h-8 !px-2 hover:[&_svg]:text-bad-text"
          onClick={onDelete}
          aria-label={t("nodesPage.deleteNodeName", { name: node.name })}
        >
          <Trash2 className="h-4 w-4" aria-hidden />
        </button>
      </div>
      <div className="mt-4 space-y-3">
        <Meter
          label={t("nodesPage.memoryAllocated")}
          text={usage(node.allocated_memory_mb, node.memory_mb)}
          pct={percent(node.allocated_memory_mb, node.memory_mb)}
        />
        <Meter
          label={t("nodesPage.diskAllocated")}
          text={usage(node.allocated_disk_mb, node.disk_mb)}
          pct={percent(node.allocated_disk_mb, node.disk_mb)}
        />
      </div>
      <div className="mt-4 flex items-center gap-2 border-t border-line pt-3 text-[12.5px] text-zinc-500">
        {servers.slice(0, 6).map((server) => (
          <span key={server.uuid} title={server.name}>
            <ServerIcon name={server.name} size={20} />
          </span>
        ))}
        <span className={servers.length > 0 ? "ml-1" : undefined}>
          {servers.length === 0
            ? t("nodesPage.noServers")
            : t("appShell.servers", { count: servers.length })}
        </span>
        {node.version && (
          <span className="ml-auto font-mono text-xs">
            {t("nodesPage.daemonVersion", { version: node.version })}
          </span>
        )}
      </div>
      {node.version_mismatch && (
        <div
          role="status"
          className="mt-5 rounded-xl border border-warn/30 bg-warn-bg p-4 text-sm text-warn-text"
        >
          <p className="font-medium">{t("nodesPage.versionMismatch", { version: node.version })}</p>
          <p className="mt-1">{t("nodesPage.upgradeTogether")}</p>
        </div>
      )}
      <UnknownServers node={node} />
      {settingsOpen && <NodeSettings node={node} onSaved={onToggleSettings} />}
    </li>
  );
}
