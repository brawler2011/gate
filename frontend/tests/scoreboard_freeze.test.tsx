import "./setup-dom";

import {afterAll, afterEach, beforeAll, describe, expect, it, spyOn} from "bun:test";
import React from "react";

import {env} from "@/lib/env";
import * as submissionsConnection from "@/lib/submissionsConnection";

import {Monitor} from "./monitor-test-utils";
import {act, cleanup, fireEvent, renderWithProviders, setupDOMEnvironment, waitFor, within} from "./test-utils";

import type {ScoreboardProblemResultModel, ScoreboardResponseModel} from "@/contracts/core/v1/schema";

const scoreboard = (results: ScoreboardProblemResultModel[]): ScoreboardResponseModel => ({
  contest_id: "contest", contest_login: "round", organization_login: "org", is_frozen: true,
  show_last_accepted: false, penalty_per_attempt: 20, ranking: "icpc", tie_break: "shared",
  problems: [{problem_id: "p", title: "A+B", ordinal: 1, bonus: 0, max_score: 100}],
  items: results.map((result, index) => ({
    user_id: `u${index}`, username: `User ${index}`, problems_solved: Number(result.solved),
    total_penalty: 40, rank: 0, problem_results: [result],
  })),
});

const result = (solved: boolean, failed_attempts: number, pending_attempts: number): ScoreboardProblemResultModel => ({
  problem_id: "p", solved, failed_attempts, pending_attempts,
});

describe("Production scoreboard freeze presentation", () => {
  let cleanupDOM: () => void;
  let add: ReturnType<typeof spyOn>;
  let wsUrl: ReturnType<typeof spyOn>;
  beforeAll(() => {
    cleanupDOM = setupDOMEnvironment();
    add = spyOn(submissionsConnection, "connectSubmissions").mockReturnValue(() => {});
    wsUrl = spyOn(env, "getWebSocketUrl").mockReturnValue("ws://localhost/ws");
  });
  afterEach(cleanup);
  afterAll(() => {
    add.mockRestore(); wsUrl.mockRestore(); cleanupDOM();
  });

  it("finds participants by organization name or username", async () => {
    const snapshot = scoreboard([result(false, 0, 0), result(false, 0, 0)]);
    snapshot.items[0].display_name = "Анна Орлова";
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={snapshot} />);
    const search = view.getByPlaceholderText("Найти участника");
    fireEvent.focus(search);
    fireEvent.change(search, {target: {value: "орлОВА"}});
    fireEvent.keyUp(search, {key: "а"});
    expect(view.getByText("Анна Орлова")).toBeTruthy();
    expect(view.getByText("@User 0")).toBeTruthy();
    await waitFor(() => expect(view.queryAllByText("@User 1")).toHaveLength(0));
    fireEvent.change(search, {target: {value: "@user 1"}});
    fireEvent.keyUp(search, {key: "1"});
    expect(await view.findByText("@User 1")).toBeTruthy();
    expect(view.queryByText("Анна Орлова")).toBeNull();
  });

  it.each([
    [false, 0, 3, "?3"],
    [false, 2, 1, "-2 1?"],
    [true, 0, 2, "+ 2?"],
    [true, 3, 2, "+3 2?"],
    [true, 0, 0, "+"],
    [true, 3, 0, "+3"],
    [false, 2, 0, "-2"],
  ])("renders solved=%s failed=%s pending=%s as %s", (solved, failed, pending, label) => {
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={scoreboard([result(solved as boolean, failed as number, pending as number)])} />);
    const cell = within(view.getAllByRole("row")[1]).getAllByRole("cell")[4];
    expect(cell.textContent).toBe(label as string);
    expect(view.getByRole("link", {name: "A"}).getAttribute("href")).toBe("/org/round/A");
  });

  it("updates credited points and the last AC column when scoring settings change live", async () => {
    const snapshot = scoreboard([result(true, 1, 0)]);
    snapshot.ranking = "points";
    snapshot.is_frozen = false;
    const accepted = "2026-01-01T10:00:00Z";
    snapshot.items[0].last_accepted_at = accepted;
    snapshot.items[0].score = 100;
    snapshot.items[0].problem_results[0].score = 100;
    let current = snapshot;
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
      async () => Response.json(current), {preconnect: () => {}},
    ));
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={snapshot} />);
    const cells = () => within(view.getAllByRole("row")[1]).getAllByRole("cell").map(cell => cell.textContent);
    try {
      expect(cells()).toEqual(["1", "@User 0", "100", "100"]);

      const updated = structuredClone(snapshot);
      updated.show_last_accepted = true;
      updated.problems[0].bonus = 10;
      updated.items[0].score = 105;
      updated.items[0].problem_results = [{...result(true, 1, 0), score: 105, bonus: 10, penalty: 5}];
      const listener = add.mock.calls.at(-1)![0] as Parameters<typeof submissionsConnection.connectSubmissions>[0];
      const signal = async (board: ScoreboardResponseModel) => {
        current = board;
        await act(async () => {
          listener.onMessage({data: JSON.stringify({
            event_type: "scoreboard.updated", payload: {contest_id: "contest"},
          })} as MessageEvent);
        });
      };
      await signal(updated);
      await waitFor(() => expect(cells().slice(0, 4)).toEqual([
        "1", "@User 0", "105", new Date(accepted).toLocaleTimeString("ru-RU"),
      ]));
      const problem = within(view.getAllByRole("row")[1]).getAllByRole("cell")[4];
      expect(within(problem).getByText("105")).toBeTruthy();
      expect(within(problem).getByText("Бонус +10")).toBeTruthy();
      expect(within(problem).getByText("Штраф −5")).toBeTruthy();
      expect(within(view.getByRole("link")).getByText("100 + 10")).toBeTruthy();
      await signal(snapshot);
      await waitFor(() => expect(cells()).toEqual(["1", "@User 0", "100", "100"]));
    } finally {
      view.unmount();
      fetch.mockRestore();
    }
  });

  it("counts frozen attempts without inflating solved totals", () => {
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={scoreboard([result(true, 1, 2), result(false, 0, 3), result(false, 0, 0)])} />);
    const summary = (name: string) => within(view.getByText(name).closest("tr")!).getAllByRole("cell")[4].textContent;
    expect(summary("Сдали")).toBe("1");
    expect(summary("Пытались")).toBe("2");

  });

  it("renders unattempted and missing results as empty cells and hides manager controls", () => {
    const snapshot = scoreboard([result(false, 0, 0), result(false, 0, -1)]);
    snapshot.items[1].problem_results = [];
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest" initialScoreboard={snapshot} />);
    for (const row of view.getAllByRole("row").slice(1, 3)) {
      expect(within(row).getAllByRole("cell")[4].textContent).toBe("");
    }
    expect(view.queryByRole("switch")).toBeNull();
  });

  it.each(["completion", "reconnect"])("preserves the manager's selected snapshot through %s and both toggles", async (trigger) => {
    const frozen = scoreboard([result(false, 0, 1), result(false, 1, 1)]);
    frozen.items = frozen.items.map((item) => ({...item, total_penalty: 0}));
    const live = {...frozen, is_frozen: false, items: [
      {...frozen.items[1], problems_solved: 1, total_penalty: 40, problem_results: [result(true, 1, 0)]},
      frozen.items[0],
    ]};
    const recovered = {...live, items: [
      {...frozen.items[0], problems_solved: 1, total_penalty: 20, problem_results: [result(true, 0, 0)]},
      live.items[0],
    ]};
    let response = live;
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
      async () => Response.json(response), {preconnect: () => {}}
    ));
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={frozen} isManager />);
    const rows = () => view.getAllByRole("row").slice(1, 3).map((row) =>
      within(row).getAllByRole("cell").map((cell) => cell.textContent)
    );
    const frozenRows = [
      ["1", "@User 0", "0", "0", "?1"],
      ["2", "@User 1", "0", "0", "-1 1?"],
    ];
    const listener = () => add.mock.calls.at(-1)![0] as Parameters<typeof submissionsConnection.connectSubmissions>[0];
    const expectRequest = (unfrozen: boolean) => {
      expect(String(fetch.mock.calls.at(-1)![0])).toContain(
        `/contests/contest/scoreboard?unfrozen=${unfrozen}`
      );
    };
    try {
      expect(rows()).toEqual(frozenRows);
      const toggle = view.getByRole("switch", {name: "Замороженный вид"}) as HTMLInputElement;
      expect(toggle.checked).toBe(false);
      await act(async () => {
        fireEvent.click(toggle);
      });
      await waitFor(() => expect(rows()).toEqual([
        ["1", "@User 1", "1", "40", "+1"],
        ["2", "@User 0", "0", "0", "?1"],
      ]));
      expectRequest(true);
      expect(toggle.checked).toBe(true);
      expect(view.getByRole("switch", {name: "Реальный монитор"})).toBeTruthy();

      response = recovered;
      const requestsBeforeRefresh = fetch.mock.calls.length;
      await act(async () => {
        if (trigger === "completion") {
          listener().onMessage({data: JSON.stringify({
            event_type: "scoreboard.updated", payload: {contest_id: "contest"},
          })} as MessageEvent);
        } else {
          listener().onStatusChange({phase: "connected"});
        }
      });
      await waitFor(() => expect(rows()).toEqual([
        ["1", "@User 0", "1", "20", "+"],
        ["2", "@User 1", "1", "40", "+1"],
      ]));
      expect(fetch.mock.calls.length).toBe(requestsBeforeRefresh + 1);
      expectRequest(true);

      response = frozen;
      await act(async () => {
        fireEvent.click(toggle);
      });
      await waitFor(() => expect(rows()).toEqual(frozenRows));
      expectRequest(false);
      expect(toggle.checked).toBe(false);
      expect(view.getByRole("switch", {name: "Замороженный вид"})).toBeTruthy();
      const requestsBeforeReconnect = fetch.mock.calls.length;
      await act(async () => {
        listener().onStatusChange({phase: "connected"});
      });
      expect(fetch.mock.calls.length).toBe(requestsBeforeReconnect + 1);
      expectRequest(false);
      expect(rows()).toEqual(frozenRows);
    } finally {
      view.unmount();
      fetch.mockRestore();
    }
  });

  it("refreshes the scoreboard at an upcoming phase boundary without WS events", async () => {
    const initial = scoreboard([result(false, 0, 1)]);
    const thawed = {...initial, is_frozen: false, items: [
      {...initial.items[0], problems_solved: 1, problem_results: [result(true, 0, 0)]},
    ]};
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
      async () => Response.json(thawed), {preconnect: () => {}},
    ));
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={initial} phaseTimes={[new Date(Date.now() + 30).toISOString()]} />);
    try {
      await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
      expect(within(view.getAllByRole("row")[1]).getAllByRole("cell")[4].textContent).toBe("+");
    } finally {
      view.unmount();
      fetch.mockRestore();
    }
  });

  it("refetches again when a scoreboard signal arrives during an in-flight GET", async () => {
    const initial = scoreboard([result(false, 0, 1)]);
    const second = {...initial, is_frozen: false, items: [
      {...initial.items[0], problems_solved: 1, problem_results: [result(true, 0, 0)]},
    ]};
    let resolveFirst!: (res: Response) => void;
    let calls = 0;
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
      () => {
        calls++;
        if (calls === 1) {
          return new Promise<Response>(resolve => {
            resolveFirst = resolve;
          });
        }
        return Promise.resolve(Response.json(second));
      },
      {preconnect: () => {}},
    ));
    const view = renderWithProviders(<Monitor orgLogin="org" contestLogin="round" contestId="contest"
      initialScoreboard={initial} />);
    const listener = add.mock.calls.at(-1)![0] as Parameters<typeof submissionsConnection.connectSubmissions>[0];
    try {
      await act(async () => {
        listener.onMessage({data: JSON.stringify({event_type: "scoreboard.updated", payload: {contest_id: "contest"}})} as MessageEvent);
      });
      await waitFor(() => expect(calls).toBe(1));
      // Second signal arrives while first GET is still in flight.
      await act(async () => {
        listener.onMessage({data: JSON.stringify({event_type: "scoreboard.updated", payload: {contest_id: "contest"}})} as MessageEvent);
      });
      await act(async () => {
        resolveFirst(Response.json(initial));
      });
      await waitFor(() => expect(calls).toBe(2));
      await waitFor(() => expect(within(view.getAllByRole("row")[1]).getAllByRole("cell")[4].textContent).toBe("+"));
    } finally {
      view.unmount();
      fetch.mockRestore();
    }
  });
});
