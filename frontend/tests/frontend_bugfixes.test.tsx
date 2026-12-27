import "./setup-dom";

import {afterEach, beforeEach, describe, expect, it, jest, spyOn} from "bun:test";

import {AdminOrgsContent} from "@/components/admin/AdminOrgsContent";
import {AdminSubmissionsContent} from "@/components/admin/AdminSubmissionsContent";
import {UrlSearchInput} from "@/components/shared/UrlSearchInput";
import {useProblemImportEvents} from "@/hooks/useProblemImportEvents";
import {env} from "@/lib/env";
import {SubmissionState} from "@/lib/lib";

import {act, cleanup, fireEvent, renderHook, renderWithProviders, waitFor} from "./test-utils";
import {flushMicrotasks, TestWebSocket} from "./websocket-test-utils";

describe("Admin search inputs", () => {
  afterEach(() => {
    cleanup();
    jest.useRealTimers();
  });

  it("keeps typed input and navigates after debounce instead of resetting to urlSearch", async () => {
    const {router, getByPlaceholderText} = renderWithProviders(
      <UrlSearchInput placeholder="Поиск контестов..." maxWidth={400} />,
      {route: "/admin/contests"},
    );
    const input = getByPlaceholderText("Поиск контестов...") as HTMLInputElement;

    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "round"}});
    fireEvent.keyUp(input, {key: "d"});
    expect(input.value).toBe("round");

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/admin/contests");
      expect(router.state.location.search).toBe("?search=round");
    });
    expect(input.value).toBe("round");
  });

  it("resets pagination and preserves other filters when searching users", async () => {
    const {router, getByPlaceholderText} = renderWithProviders(
      <UrlSearchInput placeholder="Поиск по пользователям..." />,
      {route: "/admin/users?page=3&role=admin"},
    );
    const input = getByPlaceholderText("Поиск по пользователям...") as HTMLInputElement;

    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "alice"}});
    fireEvent.keyUp(input, {key: "e"});
    expect(input.value).toBe("alice");

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/admin/users");
      expect(router.state.location.search).toBe("?role=admin&search=alice");
    });
  });
});

describe("AdminOrgsContent pagination preservation", () => {
  let fetchSpy: ReturnType<typeof spyOn<typeof globalThis, "fetch">>;

  beforeEach(() => {
    fetchSpy = spyOn(globalThis, "fetch").mockImplementation(
      Object.assign(
        async () =>
          Response.json({
            organizations: [],
            pagination: {page: 2, page_size: 10, total_items: 20, total_pages: 2},
          }),
        {preconnect: () => {}},
      ),
    );
  });

  afterEach(() => {
    cleanup();
    fetchSpy.mockRestore();
    jest.useRealTimers();
  });

  it("preserves ?page=2 when searchParams change without searchInput changing", async () => {
    jest.useFakeTimers();
    const {router} = renderWithProviders(<AdminOrgsContent page={1} />, {route: "/admin/orgs?page=1"});

    await act(async () => {
      await router.navigate("/admin/orgs?page=2");
      jest.advanceTimersByTime(400);
      await flushMicrotasks();
    });

    expect(router.state.location.search).toBe("?page=2");
  });
});

describe("AdminSubmissionsContent query parameters", () => {
  let fetchSpy: ReturnType<typeof spyOn<typeof globalThis, "fetch">>;

  beforeEach(() => {
    fetchSpy = spyOn(globalThis, "fetch").mockImplementation(
      Object.assign(
        async (input: RequestInfo | URL) => {
          const url = String(input);
          if (url.includes("/languages")) {
            return Response.json({languages: []});
          }
          return Response.json({
            submissions: [],
            pagination: {page: 1, page_size: 10, total_items: 0, total_pages: 0},
            total_count: 0,
          });
        },
        {preconnect: () => {}},
      ),
    );
  });

  afterEach(() => {
    cleanup();
    fetchSpy.mockRestore();
  });

  it("forwards numeric state and userId to GET /submissions and ignores non-numeric state", async () => {
    renderWithProviders(
      <AdminSubmissionsContent
        page={1}
        state={String(SubmissionState.ACCEPTED)}
        userId="11111111-1111-1111-1111-111111111111"
      />,
      {route: `/admin/submissions?state=${SubmissionState.ACCEPTED}&userId=11111111-1111-1111-1111-111111111111`},
    );

    await waitFor(() => {
      const call = fetchSpy.mock.calls.find(([arg]) => String(arg).includes("/submissions"));
      expect(call).toBeDefined();
      const url = new URL(String(call![0]), "http://localhost");
      expect(url.searchParams.get("state")).toBe(String(SubmissionState.ACCEPTED));
      expect(url.searchParams.get("userId")).toBe("11111111-1111-1111-1111-111111111111");
    });

    cleanup();
    fetchSpy.mockClear();

    renderWithProviders(
      <AdminSubmissionsContent page={1} state="OK" />,
      {route: "/admin/submissions?state=OK"},
    );

    await waitFor(() => {
      const call = fetchSpy.mock.calls.find(([arg]) => String(arg).includes("/submissions"));
      expect(call).toBeDefined();
      const url = new URL(String(call![0]), "http://localhost");
      expect(url.searchParams.has("state")).toBe(false);
    });
  });
});

describe("useProblemImportEvents", () => {
  const originalSocket = globalThis.WebSocket;
  let urlSpy: ReturnType<typeof spyOn<typeof env, "getWebSocketUrl">>;

  beforeEach(() => {
    TestWebSocket.instances = [];
    TestWebSocket.failConnections = false;
    globalThis.WebSocket = TestWebSocket as unknown as typeof WebSocket;
    urlSpy = spyOn(env, "getWebSocketUrl").mockReturnValue("ws://localhost/ws");
  });

  afterEach(() => {
    cleanup();
    urlSpy.mockRestore();
    globalThis.WebSocket = originalSocket;
  });

  it("ignores malformed JSON frames and detaches all socket handlers on unmount", () => {
    let calls = 0;
    const {unmount} = renderHook(() =>
      useProblemImportEvents("imp-1", true, () => {
        calls += 1;
      }),
    );

    const socket = TestWebSocket.instances[0]!;
    socket.open();
    expect(calls).toBe(1);

    // Malformed frame must not throw or trigger onChange.
    expect(() => socket.onmessage?.(new MessageEvent("message", {data: "{not-json"}))).not.toThrow();
    expect(calls).toBe(1);

    // Valid matching frame triggers onChange.
    socket.message({payload: {id: "imp-1"}});
    expect(calls).toBe(2);

    unmount();
    expect(socket.onopen).toBeNull();
    expect(socket.onmessage).toBeNull();
    expect(socket.onclose).toBeNull();
  });
});
