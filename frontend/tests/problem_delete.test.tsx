import {MantineProvider} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {QueryClient, QueryClientProvider} from "@tanstack/react-query";
import {afterAll, afterEach, beforeAll, describe, expect, it, spyOn} from "bun:test";
import React from "react";
import {createMemoryRouter, RouterProvider} from "react-router-dom";

import {WorkshopGeneralTab} from "@/components/workshop/WorkshopGeneralTab";
import {WorkshopShell} from "@/components/workshop/WorkshopShell";

import {cleanup, fireEvent, problemResponse, render, requestInit, requestUrl, setupDOMEnvironment, waitFor} from "./test-utils";

const sampleDraft = {
  revision: 1,
  title: "A + B",
  tags: [],
  type: "standard",
  grading: "pass-fail",
  time_limit_ms: 1000,
  memory_limit_mb: 256,
  main_solution: "",
  input_file: "",
  output_file: "",
  either_streams: false,
  processes: 0,
  passes: 0,
  max_score: null,
  statements: [],
  tests: [],
  solutions: [],
  validators: [],
  generators: [],
  library: {},
};

const problemPayload = (canDelete: boolean) => ({
  problem: {
    id: "prob-1",
    organization_id: "org-1",
    organization_login: "school",
    visibility: "private",
    title: "A + B",
    time_limit: 1000,
    memory_limit: 256,
    is_template: false,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    permissions: {use: true, read: true, edit: true, manage: true, delete: canDelete},
  },
});

describe("Problem deletion in workshop", () => {
  let cleanupDOM: () => void;
  let restoreFetch: (() => void) | undefined;
  let notification: ReturnType<typeof spyOn>;

  beforeAll(() => {
    cleanupDOM = setupDOMEnvironment();
    notification = spyOn(notifications, "show").mockReturnValue("test");
  });

  afterEach(() => {
    cleanup();
    restoreFetch?.();
    restoreFetch = undefined;
    notification.mockClear();
  });

  afterAll(() => {
    notification.mockRestore();
    cleanupDOM();
  });

  const mockFetch = (handler: (url: URL, init?: RequestInit) => Promise<Response>) => {
    const fetchSpy = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(requestUrl(input), "http://localhost");
        url.pathname = url.pathname.replace(/^\/api/, "");
        return handler(url, await requestInit(input, init));
      },
      {preconnect: () => {}},
    ));
    restoreFetch = () => fetchSpy.mockRestore();
    return fetchSpy;
  };

  const renderInRouter = (element: React.ReactElement, client: QueryClient) => {
    const router = createMemoryRouter(
      [
        {path: "/:slug/problems/:problem_id", element},
        {path: "/:slug/problems", element: <div>Org problems list</div>},
      ],
      {initialEntries: ["/school/problems/prob-1"]},
    );
    const view = render(
      <QueryClientProvider client={client}>
        <MantineProvider env="test">
          <RouterProvider router={router} />
        </MantineProvider>
      </QueryClientProvider>,
    );
    return {view, router};
  };

  it("hides the delete action in WorkshopShell when delete permission is absent", async () => {
    mockFetch(async (url) => {
      if (url.pathname === "/problems/prob-1/draft") {
        return Response.json(sampleDraft);
      }
      if (url.pathname === "/problems/prob-1/builds") {
        return Response.json([]);
      }
      throw new Error(`Unexpected request: ${url.pathname}`);
    });

    const client = new QueryClient({defaultOptions: {queries: {retry: false}}});
    const {view} = renderInRouter(
      <WorkshopShell slug="school" problemId="prob-1" problemTitle="A + B" canDelete={false}>
        <div>Body</div>
      </WorkshopShell>,
      client,
    );

    await view.findByText("A + B");
    expect(view.queryByLabelText("Удалить задачу")).toBeNull();
  });

  it("confirms deletion in WorkshopShell, invalidates queries, and redirects to org problems", async () => {
    let deleteAttempts = 0;
    mockFetch(async (url, init) => {
      if (url.pathname === "/problems/prob-1/draft") {
        return Response.json(sampleDraft);
      }
      if (url.pathname === "/problems/prob-1/builds") {
        return Response.json([]);
      }
      if (url.pathname === "/problems/prob-1" && init?.method === "DELETE") {
        deleteAttempts += 1;
        if (deleteAttempts === 1) {
          return problemResponse(403, "Forbidden");
        }
        return new Response(null, {status: 204});
      }
      throw new Error(`Unexpected request: ${url.pathname}`);
    });

    const client = new QueryClient({defaultOptions: {queries: {retry: false}}});
    client.setQueryData(["get", "/problems", {params: {query: {search: "A + B"}}}], {problems: []});
    client.setQueryData(["admin-problems", 1, undefined], {problems: []});
    client.setQueryData(["problem", "prob-1"], problemPayload(true));

    const invalidateSpy = spyOn(client, "invalidateQueries");
    const {view, router} = renderInRouter(
      <WorkshopShell slug="school" problemId="prob-1" problemTitle="A + B" canDelete>
        <div>Body</div>
      </WorkshopShell>,
      client,
    );

    fireEvent.click(await view.findByLabelText("Удалить задачу"));
    expect(await view.findByText(/тесты, решения и генераторы/)).toBeTruthy();

    fireEvent.click(view.getByRole("button", {name: "Удалить"}));
    await waitFor(() => expect(deleteAttempts).toBe(1));
    expect(router.state.location.pathname).toBe("/school/problems/prob-1");
    expect(view.getByRole("button", {name: "Удалить"})).toBeTruthy();

    fireEvent.click(view.getByRole("button", {name: "Удалить"}));
    await view.findByText("Org problems list");
    expect(deleteAttempts).toBe(2);
    expect(router.state.location.pathname).toBe("/school/problems");

    const invalidatedKeys = invalidateSpy.mock.calls.map((call) => call[0]?.queryKey);
    expect(invalidatedKeys).toContainEqual(["get", "/problems"]);
    expect(invalidatedKeys).toContainEqual(["admin-problems"]);
    expect(client.getQueryData(["problem", "prob-1"])).toBeUndefined();
  });

  it("renders danger zone in WorkshopGeneralTab only when delete permission is granted", async () => {
    let deleted = false;
    let canDelete = false;
    mockFetch(async (url, init) => {
      if (url.pathname === "/problems/prob-1/draft") {
        return Response.json(sampleDraft);
      }
      if (url.pathname === "/problems/tags") {
        return Response.json([]);
      }
      if (url.pathname === "/problems/prob-1" && (!init?.method || init.method === "GET")) {
        return Response.json(problemPayload(canDelete));
      }
      if (url.pathname === "/problems/prob-1" && init?.method === "DELETE") {
        deleted = true;
        return new Response(null, {status: 204});
      }
      throw new Error(`Unexpected request: ${url.pathname}`);
    });

    const clientNoDelete = new QueryClient({defaultOptions: {queries: {retry: false}}});
    const first = renderInRouter(<WorkshopGeneralTab problemId="prob-1" />, clientNoDelete);
    await first.view.findByText("Каталог");
    expect(first.view.queryByText("Опасная зона")).toBeNull();
    expect(first.view.queryByRole("button", {name: "Удалить задачу"})).toBeNull();
    cleanup();

    canDelete = true;
    const clientWithDelete = new QueryClient({defaultOptions: {queries: {retry: false}}});
    const second = renderInRouter(<WorkshopGeneralTab problemId="prob-1" />, clientWithDelete);
    fireEvent.click(await second.view.findByRole("button", {name: "Удалить задачу"}));
    expect(await second.view.findByText(/Это действие нельзя отменить/)).toBeTruthy();

    fireEvent.click(second.view.getByRole("button", {name: "Удалить"}));
    await second.view.findByText("Org problems list");
    expect(deleted).toBe(true);
    expect(second.router.state.location.pathname).toBe("/school/problems");
  });
});
