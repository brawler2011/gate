import "./setup-dom";

import {notifications} from "@mantine/notifications";
import {QueryClient, QueryClientProvider} from "@tanstack/react-query";
import {afterEach, beforeEach, expect, it, spyOn} from "bun:test";
import React from "react";

import {ContestEventsListener} from "@/components/contests/ContestEventsListener";
import {ContestMonitorTable} from "@/components/contests/ContestMonitorTable";
import {ContestMessagesClient} from "@/components/contests/messages/ContestMessagesClient";
import {SubmissionsProvider} from "@/contexts/SubmissionsProvider";
import {api} from "@/lib/api";
import {env} from "@/lib/env";

import {act, cleanup, fireEvent, renderWithProviders, waitFor} from "./test-utils";
import {flushMicrotasks, TestWebSocket} from "./websocket-test-utils";

import type {ContestModel, UserModel} from "@/contracts/core/v1/schema";

const pagination = {page_size: 50, total_items: 0, page: 1, total_pages: 0};
const originalSocket = globalThis.WebSocket;
let fetch: ReturnType<typeof spyOn<typeof globalThis, "fetch">>;
let show: ReturnType<typeof spyOn<typeof notifications, "show">>;
let wsUrl: ReturnType<typeof spyOn<typeof env, "getWebSocketUrl">>;
beforeEach(() => {
  TestWebSocket.instances = [];
  TestWebSocket.failConnections = false;
  globalThis.WebSocket = TestWebSocket as unknown as typeof WebSocket;
  show = spyOn(notifications, "show").mockReturnValue("notice");
  wsUrl = spyOn(env, "getWebSocketUrl").mockReturnValue("ws://localhost/ws");
  fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(async (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.includes("/announcements")) {
      return Response.json({announcements: [], pagination});
    }
    if (url.includes("/clarifications")) {
      return Response.json({clarifications: [], pagination});
    }
    return Response.json({items: [], problems: [], is_frozen: false});
  }, {preconnect: () => {}}));
});
afterEach(async () => {
  cleanup();
  await flushMicrotasks();
  fetch.mockRestore(); show.mockRestore(); wsUrl.mockRestore();
  globalThis.WebSocket = originalSocket;
});

it("updates a cached monitor while its table is unmounted without HTTP", async () => {
  const client = new QueryClient({defaultOptions: {queries: {retry: false, staleTime: Infinity, gcTime: Infinity}}});
  let username = "Original participant";
  fetch.mockImplementation(Object.assign(async () => Response.json({is_frozen: false, problems: [], items: [{
    user_id: "user", username, problems_solved: 0, total_penalty: 0, problem_results: [],
  }]}), {preconnect: () => {}}));
  const Screen = () => {
    const [visible, setVisible] = React.useState(true);
    return <QueryClientProvider client={client}>
      <SubmissionsProvider contestId="contest" orgLogin="org" contestLogin="round" userId="user">
        <button onClick={() => setVisible(!visible)}>Toggle monitor</button>
        {visible && <ContestMonitorTable orgLogin="org" contestLogin="round" contestId="contest" />}
      </SubmissionsProvider>
    </QueryClientProvider>;
  };
  const view = renderWithProviders(<Screen />);
  try {
    await waitFor(() => expect(view.getByText(`@${username}`)).toBeTruthy());
    await act(async () => TestWebSocket.instances[0].open());
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    fireEvent.click(view.getByRole('button', {name: 'Toggle monitor'}));
    username = "New participant";
    await act(async () => TestWebSocket.instances[0].message({event_type: "scoreboard.updated",
      payload: {contest_id: "contest"}}));
    fireEvent.click(view.getByRole('button', {name: 'Toggle monitor'}));
    await waitFor(() => expect(view.getByText(`@${username}`)).toBeTruthy());
    expect(TestWebSocket.instances).toHaveLength(1);
  } finally {
    view.unmount(); client.clear();
  }
});

it("refreshes announcements and answers after reconnect without a replayed event", async () => {
  const client = new QueryClient({defaultOptions: {queries: {retry: false, staleTime: Infinity}}});
  const path = {contest_id: "contest"};
  for (const resource of ["announcements", "clarifications"] as const) {
    client.setQueryData(api.queryOptions("get", `/contests/{contest_id}/${resource}`,
      {params: {path}}).queryKey, {[resource]: [], pagination});
  }
  renderWithProviders(<QueryClientProvider client={client}>
    <ContestEventsListener contestId="contest" currentUserId="user" />
  </QueryClientProvider>);
  await act(flushMicrotasks);
  await act(async () => TestWebSocket.instances[0].open());
  expect(client.getQueryCache().getAll().every(q => q.state.isInvalidated)).toBe(true);
  for (const query of client.getQueryCache().getAll()) {
    client.setQueryData(query.queryKey, query.state.data);
  }
  await act(async () => TestWebSocket.instances[0].disconnect());
  await act(async () => {
    await new Promise(resolve => setTimeout(resolve, 1100));
  });
  await act(async () => TestWebSocket.instances.at(-1)!.open());
  expect(client.getQueryCache().getAll().every(q => q.state.isInvalidated)).toBe(true);
  client.clear();
});

it("refreshes messages invalidated while their page is unmounted", async () => {
  const client = new QueryClient({defaultOptions: {queries: {retry: false, staleTime: Infinity, gcTime: Infinity}}});
  let title = "Old announcement";
  let question = "Old question";
  fetch.mockImplementation(Object.assign(async (input: RequestInfo | URL) => Response.json(
    String(input).includes("/announcements")
      ? {announcements: [{id: "ann", title, body: "News", created_at: "2026-11-01T00:00:00Z"}], pagination}
      : {clarifications: [{id: "clar", question, status: "pending", created_at: "2026-11-01T00:00:00Z"}], pagination},
  ), {preconnect: () => {}}));
  const Screen = () => {
    const [visible, setVisible] = React.useState(true);
    return <QueryClientProvider client={client}>
      <ContestEventsListener contestId="contest" currentUserId="user" />
      <button onClick={() => setVisible(!visible)}>Toggle messages</button>
      {visible && <ContestMessagesClient contest={{id: "contest"} as ContestModel}
        user={{id: "user"} as UserModel} isModerator={false} />}
    </QueryClientProvider>;
  };
  const view = renderWithProviders(<Screen />);
  try {
    await waitFor(() => expect(view.getByText(title)).toBeTruthy());
    await act(flushMicrotasks);
    expect(fetch).toHaveBeenCalledTimes(2);
    fireEvent.click(view.getByRole("button", {name: "Toggle messages"}));
    title = "Fresh announcement";
    question = "Fresh question";
    await act(async () => {
      const socket = TestWebSocket.instances[0];
      socket.message({event_type: "contest.announcement_created", payload: {id: "ann", title}});
      socket.message({event_type: "contest.clarification_answered", payload: {user_id: "user", answer: "Yes"}});
    });
    expect(fetch).toHaveBeenCalledTimes(2);
    fireEvent.click(view.getByRole("button", {name: "Toggle messages"}));
    await waitFor(() => expect(view.getByText(title)).toBeTruthy());
    fireEvent.click(view.getByRole("tab", {name: /Вопросы жюри/}));
    await waitFor(() => expect(view.getByText(question)).toBeTruthy());
    expect(fetch).toHaveBeenCalledTimes(4);
    expect(TestWebSocket.instances).toHaveLength(1);
  } finally {
    view.unmount(); client.clear();
  }
});
