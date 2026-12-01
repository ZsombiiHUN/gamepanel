import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, call, type components } from "../../api/client";
import { invalidates, keys } from "../../api/queries";
import { ErrorBox } from "../../components/ui";

type NodeView = components["schemas"]["NodeView"];

/** Servers a node has that the panel does not know, left behind by a delete while it was offline. */
export function UnknownServers({ node }: { node: NodeView }) {
  const { t } = useTranslation();
  const remove = useMutation({
    mutationFn: (uuid: string) =>
      call(api.DELETE("/nodes/{id}/unknown/{uuid}", { params: { path: { id: node.id, uuid } } })),
    meta: invalidates(keys.nodes),
  });
  if (node.unknown_servers.length === 0) return null;

  return (
    <div
      role="status"
      className="mt-5 rounded-xl border border-warn/30 bg-warn-bg p-4 text-sm text-warn-text"
    >
      <p className="font-medium">
        {t("nodesPage.unknownServers", { count: node.unknown_servers.length })}
      </p>
      <p className="mt-1 text-warn-text">{t("nodesPage.leftBehindByADelete")}</p>
      <ul className="mt-3 space-y-2">
        {node.unknown_servers.map((uuid) => (
          <li key={uuid} className="flex items-center justify-between gap-3">
            <span className="truncate font-mono text-xs">{uuid}</span>
            <button
              type="button"
              className="btn btn-danger !py-1 text-xs"
              disabled={remove.isPending || !node.online}
              title={
                node.online
                  ? t("nodesPage.deleteItsContainerAndFiles")
                  : t("nodesPage.theNodeIsOffline")
              }
              onClick={() =>
                window.confirm(t("nodesPage.confirmRemoveUnknown", { uuid, node: node.name })) &&
                remove.mutate(uuid)
              }
            >
              {t("common.remove")}
            </button>
          </li>
        ))}
      </ul>
      {remove.error && (
        <div className="mt-3">
          <ErrorBox error={remove.error} />
        </div>
      )}
    </div>
  );
}
