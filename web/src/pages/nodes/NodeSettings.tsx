import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, call, type components } from "../../api/client";
import { invalidates, keys } from "../../api/queries";
import { ErrorBox, Field } from "../../components/ui";
import { NodeLocationForm } from "../NodeLocationForm";

type NodeView = components["schemas"]["NodeView"];

/** A node's capacity, SFTP address and location, each saved on its own. */
export function NodeSettings({ node, onSaved }: { node: NodeView; onSaved: () => void }) {
  return (
    <>
      <CapacityForm node={node} onSaved={onSaved} />
      <SftpForm node={node} />
      <NodeLocationForm node={node} />
    </>
  );
}

function CapacityForm({ node, onSaved }: { node: NodeView; onSaved: () => void }) {
  const { t } = useTranslation();
  const [memory, setMemory] = useState(String(node.memory_mb));
  const [disk, setDisk] = useState(String(node.disk_mb));
  const [overallocate, setOverallocate] = useState(String(node.overallocate_pct));
  const save = useMutation({
    mutationFn: () =>
      call(
        api.PUT("/nodes/{id}/capacity", {
          params: { path: { id: node.id } },
          body: {
            memory_mb: Number(memory) || 0,
            disk_mb: Number(disk) || 0,
            overallocate_pct: Number(overallocate) || 0,
          },
        }),
      ),
    meta: invalidates(keys.nodes),
    onSuccess: onSaved,
  });

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
      className="mt-5 space-y-3 border-t border-line pt-4"
    >
      <div className="grid gap-3 sm:grid-cols-3">
        <Field label={t("nodesPage.memoryMb")}>
          {(id) => (
            <input
              id={id}
              className="input"
              type="number"
              min={0}
              value={memory}
              onChange={(e) => setMemory(e.target.value)}
            />
          )}
        </Field>
        <Field label={t("nodesPage.diskMb")}>
          {(id) => (
            <input
              id={id}
              className="input"
              type="number"
              min={0}
              value={disk}
              onChange={(e) => setDisk(e.target.value)}
            />
          )}
        </Field>
        <Field label={t("nodesPage.overAllocate")}>
          {(id) => (
            <input
              id={id}
              className="input"
              type="number"
              min={0}
              max={1000}
              value={overallocate}
              onChange={(e) => setOverallocate(e.target.value)}
            />
          )}
        </Field>
      </div>
      <p className="text-xs text-zinc-500">{t("nodesPage.existingServersAreNotChanged")}</p>
      <ErrorBox error={save.error} />
      <button type="submit" className="btn btn-primary" disabled={save.isPending}>
        {t("nodesPage.saveCapacity")}
      </button>
    </form>
  );
}

function SftpForm({ node }: { node: NodeView }) {
  const { t } = useTranslation();
  const [host, setHost] = useState(node.sftp_host);
  const [port, setPort] = useState(node.sftp_port ? String(node.sftp_port) : "");
  const save = useMutation({
    mutationFn: () =>
      call(
        api.PUT("/nodes/{id}/sftp", {
          params: { path: { id: node.id } },
          body: { host: host.trim(), port: Number(port) || 0 },
        }),
      ),
    meta: invalidates(keys.nodes),
  });

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
      className="mt-5 space-y-3 border-t border-line pt-4"
    >
      <div className="grid gap-3 sm:grid-cols-3">
        <div className="sm:col-span-2">
          <Field label={t("nodesPage.sftpHost")} hint={t("nodesPage.hostNameOrIpAddress")}>
            {(id) => (
              <input
                id={id}
                className="input font-mono"
                placeholder={t("nodesPage.node1ExampleCom")}
                maxLength={253}
                value={host}
                onChange={(e) => setHost(e.target.value)}
              />
            )}
          </Field>
        </div>
        <Field label={t("nodesPage.sftpPort2")} hint={t("nodesPage.emptyWhatTheDaemonListens")}>
          {(id) => (
            <input
              id={id}
              className="input"
              type="number"
              min={0}
              max={65535}
              placeholder="2022"
              value={port}
              onChange={(e) => setPort(e.target.value)}
            />
          )}
        </Field>
      </div>
      <ErrorBox error={save.error} />
      <div className="flex items-center gap-3">
        <button type="submit" className="btn btn-primary" disabled={save.isPending}>
          {t("nodesPage.saveSftpAddress")}
        </button>
        {save.isSuccess && (
          <span role="status" className="text-sm text-good-text">
            {t("nodesPage.saved")}
          </span>
        )}
      </div>
    </form>
  );
}
