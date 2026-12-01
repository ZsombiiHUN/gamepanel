// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { SchedulesTab } from "./SchedulesTab";
import { Toaster } from "../components/Toaster";
import { FakeApi, renderWithClient } from "../test/harness";
import { server } from "../test/fixtures";
import type { components } from "../api/client";

const srv = server({ name: "Survival SMP" });
const nightly = {
  id: 7,
  server_uuid: srv.uuid,
  name: "Nightly backup",
  cron: "30 4 * * *",
  enabled: true,
  only_when_online: false,
  created_by: 1,
  last_run: 0,
  last_status: "",
  next_run: 0,
  tasks: [{ action: "backup", payload: "", offset_seconds: 0, continue_on_failure: false }],
} as components["schemas"]["Schedule"];

function setup(list = [nightly]) {
  const api = new FakeApi({
    [`GET /api/servers/${srv.uuid}`]: srv,
    [`GET /api/servers/${srv.uuid}/schedules`]: list,
  }).install();
  renderWithClient(
    <>
      <SchedulesTab uuid={srv.uuid} />
      <Toaster />
    </>,
  );
  return api;
}

describe("SchedulesTab", () => {
  it("says when a schedule runs in plain words", async () => {
    setup([nightly, { ...nightly, id: 8, name: "Weekly restart", cron: "0 5 * * 1" }]);
    expect(await screen.findByText("At 04:30")).toBeTruthy();
    expect(screen.getByText("At 05:00, only on Monday")).toBeTruthy();
  });

  it("describes the cron being typed and warns when it does not parse", async () => {
    setup([]);
    const input = await screen.findByLabelText(/Cron/);
    expect(screen.getByText("At 04:00")).toBeTruthy();
    await userEvent.clear(input);
    await userEvent.type(input, "*/15 * * * *");
    expect(screen.getByText("Every 15 minutes")).toBeTruthy();
    await userEvent.clear(input);
    await userEvent.type(input, "every day");
    expect(screen.getByText("Not a valid cron expression")).toBeTruthy();
  });

  it("confirms with a toast when a schedule is started by hand", async () => {
    const api = setup();
    api.on({
      [`POST /api/servers/${srv.uuid}/schedules/7/run`]: () => new Response(null, { status: 204 }),
    });
    await userEvent.click(await screen.findByRole("button", { name: /Run Nightly backup now/ }));
    expect(await screen.findByText("Schedule started")).toBeTruthy();
  });
});
