import "./setup-dom";

import {afterEach, describe, expect, it, spyOn} from "bun:test";

import {VirtualRunButton} from "@/components/contests/VirtualRunButton";
import {SessionProvider} from "@/contexts/SessionContext";

import {act, cleanup, fireEvent, renderWithProviders, setupDOMEnvironment, waitFor} from "./test-utils";

import type {ContestModel, VirtualRunModel} from "@/contracts/core/v1/schema";

const user = {
  kind: "personal" as const, must_change_password: false,
  id: "u1", username: "alice", role: "user", created_at: "2026-10-01", updated_at: "2026-10-01"};

const makeContest = (startVirtual: boolean): ContestModel => ({
  id: "c1",
  login: "round",
  organization_id: "o1",
  organization_login: "school",
  title: "Round 1",
  place: "",
  description: "",
  visibility: "public",
  score_policy: "last",
  penalty: 20,
  try_limit: 0,
  ignore_ce: false,
  show_last_accepted: false,
  scoreboard_during: "public",
  scoreboard_after: "public",
  submissions_during: "participant",
  submissions_after: "public",
  sources_during: "participant",
  sources_after: "public",
  reports_during: "participant",
  reports_after: "public",
  tutorials_during: "moderator",
  tutorials_after: "public",
  pdfs: "public",
  feedback_during: "full",
  feedback_after: "full",
  freeze_hides_attempts: false,
  freeze_status: "auto",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  start_time: "2026-01-01T10:00:00Z",
  end_time: "2026-01-01T15:00:00Z",
  enable_drafts: false,
  allow_clarifications: false,
  enable_upsolving: true,
  allow_virtual: true,
  pretests: false,
  ranking: "icpc",
  tie_break: "time",
  join_policy: "open",
  hide_statements: false,
  languages: [],
  permissions: {
    view_problems: true,
    submit: true,
    list_own_submissions: true,
    list_submissions: false,
    view_submission_details: false,
    view_scoreboard: true,
    manage: false,
    delete: false,
    start_virtual: startVirtual,
    download_pdfs: false,
  },
});

afterEach(cleanup);

describe("VirtualRunButton", () => {
  it("updates button state immediately on start and early finish without page reload", async () => {
    const closeDOM = setupDOMEnvironment();
    let virtualRun: VirtualRunModel | undefined;
    let canStart = true;

    const fetchSpy = spyOn(globalThis, "fetch").mockImplementation(Object.assign(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), "http://localhost");
      const method = (init?.method ?? "GET").toUpperCase();
      if (url.pathname === "/api/users/me" && method === "GET") {
        return Response.json({user});
      }
      if (url.pathname === "/api/organizations/school/contests/round" && method === "GET") {
        return Response.json({
          contest: makeContest(canStart),
          problems: [],
          ...(virtualRun ? {virtual_run: virtualRun} : {}),
        });
      }
      if (url.pathname === "/api/contests/c1/virtual" && method === "POST") {
        const now = Date.now();
        virtualRun = {
          started_at: new Date(now).toISOString(),
          ends_at: new Date(now + 5 * 60 * 60 * 1000).toISOString(),
        };
        canStart = false;
        return Response.json(virtualRun);
      }
      if (url.pathname === "/api/contests/c1/virtual" && method === "PATCH") {
        // Simulate finishing a few milliseconds after mount so ends_at > initial mount time.
        const finishedAt = Date.now();
        virtualRun = {
          started_at: virtualRun!.started_at,
          ends_at: new Date(finishedAt).toISOString(),
        };
        return new Response(null, {status: 204});
      }
      throw new Error(`Unexpected request: ${method} ${url.pathname}`);
    }, {preconnect: () => {}}));

    try {
      const ui = (
        <SessionProvider initialUser={user}>
          <VirtualRunButton contest={makeContest(true)} orgLogin="school" />
        </SessionProvider>
      );
      const view = renderWithProviders(ui);

      // Start virtual run
      const startTrigger = await view.findByRole("button", {name: "Виртуальное участие"});
      fireEvent.click(startTrigger);
      const confirmStart = await view.findByRole("button", {name: "Начать"});
      await act(async () => {
        fireEvent.click(confirmStart);
      });

      // Button should switch to "Завершить виртуально" without reload
      const finishTrigger = await view.findByRole("button", {name: "Завершить виртуально"});
      expect(finishTrigger).toBeTruthy();

      // Wait briefly so finish timestamp is strictly after mount time
      await new Promise((r) => setTimeout(r, 20));

      fireEvent.click(finishTrigger);
      const confirmFinish = await view.findByRole("button", {name: "Завершить"});
      await act(async () => {
        fireEvent.click(confirmFinish);
      });

      // Button should disappear (no longer replaying) without reload
      await waitFor(() => {
        expect(view.queryByRole("button", {name: "Завершить виртуально"})).toBeNull();
      });
    } finally {
      closeDOM();
      fetchSpy.mockRestore();
    }
  });
});
