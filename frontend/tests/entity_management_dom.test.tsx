import {notifications} from "@mantine/notifications";
import {afterAll, afterEach, beforeAll, describe, expect, it, spyOn} from "bun:test";
import React from "react";

import TeamsPage, {loader as teamsLoader} from "@/pages/orgs/teams/TeamsPage";

import {cleanup, fireEvent, problemResponse, renderRoute, requestInit, requestUrl, setupDOMEnvironment} from "./test-utils";

describe("Production entity management", () => {
  let cleanupDOM: () => void;
  let restoreFetch: () => void;
  let notification: ReturnType<typeof spyOn>;
  beforeAll(() => {
    cleanupDOM = setupDOMEnvironment();
    notification = spyOn(notifications, "show").mockReturnValue("test");
  });
  afterEach(() => {
    cleanup(); restoreFetch?.(); notification.mockClear();
  });
  afterAll(() => {
    notification.mockRestore(); cleanupDOM();
  });

  const mockFetch = (handler: (url: URL, init?: RequestInit) => Promise<Response>) => {
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(requestUrl(input), "http://localhost");
        url.pathname = url.pathname.replace(/^\/api/, "");
        return handler(url, await requestInit(input, init));
      }, {preconnect: () => {}},
    ));
    restoreFetch = () => fetch.mockRestore();
    return fetch;
  };

  const renderTeams = (manage: boolean, canDelete: boolean) => {
    let name = "Alpha";
    let deleted = false;
    let rejectDelete = true;
    mockFetch(async (url, init) => {
      if (url.pathname === "/organizations/school") {
        return Response.json({organization: {id: "org", login: "school", permissions: {create: false}}});
      }
      if (url.pathname === "/teams") {
        return Response.json({teams: deleted ? [] : [{
          id: "team", name, created_at: "2026-10-01", permissions: {manage, delete: canDelete},
        }]});
      }
      if (url.pathname === "/teams/team" && init?.method === "PATCH") {
        const body = JSON.parse(String(init.body));
        expect(body).toEqual({name: body.name});
        if (body.name === "Taken") {
          return problemResponse(409, "Name taken");
        }
        name = body.name;
        return new Response(null, {status: 204});
      }
      if (url.pathname === "/teams/team" && init?.method === "DELETE") {
        if (rejectDelete) {
          rejectDelete = false;
          return problemResponse(403, "Forbidden");
        }
        deleted = true;
        return new Response(null, {status: 204});
      }
      throw new Error(url.pathname);
    });
    return renderRoute(<TeamsPage />, "/:slug/teams", teamsLoader, "/school/teams");
  };

  it("lets a team manager correct a rejected name and keeps the team link", async () => {
    const view = renderTeams(true, false);
    fireEvent.click(await view.findByTitle("Переименовать команду"));
    expect(view.queryByTitle("Удалить команду")).toBeNull();
    const input = await view.findByDisplayValue("Alpha");
    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "Taken"}});
    fireEvent.keyUp(input, {key: "n"});
    fireEvent.submit(input.closest("form")!);
    await view.findByText("Не удалось переименовать команду");
    expect(view.getByDisplayValue("Taken")).toBeTruthy();
    expect(view.getByRole("link", {name: "Alpha"})).toBeTruthy();
    fireEvent.change(input, {target: {value: "  Beta  "}});
    fireEvent.keyUp(input, {key: " "});
    fireEvent.submit(input.closest("form")!);
    expect((await view.findByRole("link", {name: "Beta"})).getAttribute("href")).toBe("/school/teams/team");
  });
});
