import { useState, type SubmitEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { Loader2, Plus } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, call } from "../../api/client";
import { invalidates, keys } from "../../api/queries";
import { ErrorBox, Field, Section } from "../../components/ui";

/** Creates a node. Capacity fields are strings so they can be cleared while typing; empty means 0. */
export function AddNodeForm({
  onStart,
  onCreated,
}: {
  /** Called when the form is submitted, before the request. */
  onStart: () => void;
  onCreated: (node: { name: string; token: string }) => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [portStart, setPortStart] = useState(25565);
  const [portEnd, setPortEnd] = useState(25665);
  const [memory, setMemory] = useState("0");
  const [disk, setDisk] = useState("0");
  const [overallocate, setOverallocate] = useState("0");

  const create = useMutation({
    mutationFn: () =>
      call(
        api.POST("/nodes", {
          body: {
            name,
            port_start: portStart,
            port_end: portEnd,
            memory_mb: Number(memory) || 0,
            disk_mb: Number(disk) || 0,
            overallocate_pct: Number(overallocate) || 0,
          },
        }),
      ),
    meta: invalidates(keys.nodes),
    onSuccess: (reply) => {
      onCreated({ name: reply.node.name, token: reply.token });
      setName("");
    },
  });

  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    onStart();
    create.mutate();
  };

  return (
    <form onSubmit={submit}>
      <Section
        title={t("nodesPage.addANode")}
        desc={t("nodesPage.creatingANodeGivesYou")}
        footer={
          <>
            <span>{t("nodesPage.serversOnThisNodeGet")}</span>
            <button type="submit" className="btn btn-primary" disabled={create.isPending}>
              {create.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" aria-hidden />
              ) : (
                <Plus className="h-4 w-4" aria-hidden />
              )}{" "}
              {t("nodesPage.createNode")}
            </button>
          </>
        }
      >
        <div className="grid gap-4 sm:grid-cols-3">
          <div className="sm:col-span-3 sm:max-w-md">
            <Field label={t("common.name")}>
              {(id) => (
                <input
                  id={id}
                  className="input"
                  required
                  autoFocus
                  maxLength={64}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              )}
            </Field>
          </div>
          <Field label={t("nodesPage.portRangeStart")}>
            {(id) => (
              <input
                id={id}
                className="input"
                type="number"
                min={1024}
                max={65535}
                required
                value={portStart}
                onChange={(e) => setPortStart(Number(e.target.value))}
              />
            )}
          </Field>
          <Field label={t("nodesPage.portRangeEnd")}>
            {(id) => (
              <input
                id={id}
                className="input"
                type="number"
                min={1024}
                max={65535}
                required
                value={portEnd}
                onChange={(e) => setPortEnd(Number(e.target.value))}
              />
            )}
          </Field>
          <span className="hidden sm:block" />
          <Field label={t("nodesPage.memoryCapacityMb")} hint={t("nodesPage.0NotTracked")}>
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
          <Field label={t("nodesPage.diskCapacityMb")} hint={t("nodesPage.0NotTracked")}>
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
          <Field label={t("nodesPage.overAllocate")} hint={t("nodesPage.limitsMayAddUpTo")}>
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
        <div className="mt-3">
          <ErrorBox error={create.error} />
        </div>
      </Section>
    </form>
  );
}
