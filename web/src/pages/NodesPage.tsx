import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { HardDrive, Plus, X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, call, type components } from "../api/client";
import { invalidates, keys, locationsQuery, nodesQuery, serversQuery } from "../api/queries";
import { ConfirmDialog } from "../components/dialogs";
import { Empty, ErrorBox, PageHeader, Spinner } from "../components/ui";
import { locationLabel } from "./NodeLocationForm";
import { AddNodeForm } from "./nodes/AddNodeForm";
import { NodeCard } from "./nodes/NodeCard";
import { NodeToken } from "./nodes/NodeToken";

type NodeView = components["schemas"]["NodeView"];

export function NodesPage() {
  const { t } = useTranslation();
  const nodes = useQuery(nodesQuery);
  const servers = useQuery(serversQuery);
  const locations = useQuery(locationsQuery);
  const [adding, setAdding] = useState(false);
  const [created, setCreated] = useState<{ name: string; token: string } | null>(null);
  // One node's settings are open at a time.
  const [settingsFor, setSettingsFor] = useState<number | null>(null);
  const [toDelete, setToDelete] = useState<NodeView | null>(null);

  const serversByNode = new Map<number, { uuid: string; name: string }[]>();
  for (const server of servers.data ?? []) {
    serversByNode.set(server.node_id, [...(serversByNode.get(server.node_id) ?? []), server]);
  }
  const locationName = (node: NodeView) =>
    node.location_id > 0
      ? (locationLabel(locations.data?.find((loc) => loc.id === node.location_id)) ??
        `#${node.location_id}`)
      : null;

  const remove = useMutation({
    mutationFn: (id: number) => call(api.DELETE("/nodes/{id}", { params: { path: { id } } })),
    meta: invalidates(keys.nodes),
    onSuccess: () => setToDelete(null),
  });

  return (
    <div>
      <PageHeader
        title={t("nodesPage.nodes")}
        sub={t("nodesPage.machinesThatRunYourGame")}
        actions={
          <button
            type="button"
            className="btn btn-primary"
            aria-expanded={adding}
            onClick={() => setAdding(!adding)}
          >
            {adding ? (
              <X className="h-4 w-4" aria-hidden />
            ) : (
              <Plus className="h-4 w-4" aria-hidden />
            )}{" "}
            {adding ? t("common.cancel") : t("nodesPage.addNode")}
          </button>
        }
      />

      <div className="space-y-5">
        {created && (
          <NodeToken name={created.name} token={created.token} onDismiss={() => setCreated(null)} />
        )}

        {adding && (
          <AddNodeForm
            onStart={() => setCreated(null)}
            onCreated={(node) => {
              setCreated(node);
              setAdding(false);
            }}
          />
        )}

        {nodes.isPending && <Spinner />}
        <ErrorBox error={nodes.error} />
        {nodes.data?.length === 0 && !adding && (
          <Empty
            icon={<HardDrive className="h-5 w-5" aria-hidden />}
            title={t("nodesPage.noNodesYet")}
          >
            {t("nodesPage.addANodeThenStart")}
          </Empty>
        )}

        <ul className="grid gap-3 lg:grid-cols-2">
          {nodes.data?.map((node) => (
            <NodeCard
              key={node.id}
              node={node}
              locationName={locationName(node)}
              servers={serversByNode.get(node.id) ?? []}
              settingsOpen={settingsFor === node.id}
              onToggleSettings={() => setSettingsFor(settingsFor === node.id ? null : node.id)}
              onDelete={() => setToDelete(node)}
            />
          ))}
        </ul>
      </div>

      <ConfirmDialog
        open={!!toDelete}
        title={t("nodesPage.confirmDelete", { name: toDelete?.name ?? "" })}
        body={t("nodesPage.theNodeSTokenStops")}
        confirmLabel={t("nodesPage.deleteNode")}
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => toDelete && remove.mutate(toDelete.id)}
        onCancel={() => {
          setToDelete(null);
          remove.reset();
        }}
      />
    </div>
  );
}
