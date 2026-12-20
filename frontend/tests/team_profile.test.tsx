import "./setup-dom";

import {afterAll, afterEach, beforeAll, describe, expect, it, spyOn} from "bun:test";
import React from "react";

import Page, {loader} from "@/pages/orgs/teams/detail/TeamPage";

import {cleanup, fireEvent, renderRoute, setupDOMEnvironment, waitFor} from "./test-utils";

import type {ContestModel, TeamModel} from "@/contracts/core/v1/schema";

const team: TeamModel = {
  permissions: {manage: false, delete: false, leave: false},
  id: "team", organization_id: "org", name: "Gate Team", description: "Our team", archived: false,
  created_at: "2026-10-01", updated_at: "2026-10-01",
};
const contest = (id: string, schedule: Partial<ContestModel> = {}): ContestModel => ({
  permissions: {
    view_problems: false, submit: false, list_own_submissions: false, list_submissions: false,
    view_submission_details: false, view_scoreboard: false, manage: false, delete: false, start_virtual: false,
    download_pdfs: false,
  },
  id, login: id, organization_id: "org", organization_login: "school", title: id, place: "",
  description: "", visibility: "public", scoreboard_during: "public", scoreboard_after: "public",
  submissions_during: "public", submissions_after: "public", sources_during: "public", sources_after: "public",
  reports_during: "public", reports_after: "public", tutorials_during: "public", tutorials_after: "public", pdfs: "public", feedback_during: "full", feedback_after: "full",
  freeze_hides_attempts: false, freeze_status: "auto" as ContestModel["freeze_status"], ranking: "icpc", score_policy: "best", penalty: 20, try_limit: 0, ignore_ce: true, show_last_accepted: false, tie_break: "shared",
  hide_statements: false,
  enable_drafts: true,
  allow_clarifications: true,
  enable_upsolving: true,
  allow_virtual: false,
  pretests: false,
  join_policy: "open",
  languages: [],
  created_at: "2026-10-01", updated_at: "2026-10-01", ...schedule,
});

describe("Team profile through the production page", () => {
  let cleanupDOM: () => void;
  let restoreFetch: (() => void) | undefined;

  beforeAll(() => {
    cleanupDOM = setupDOMEnvironment();
  });
  afterEach(() => {
    cleanup();
    restoreFetch?.();
  });
  afterAll(() => {
    cleanupDOM();
  });

  const mockApi = ({
    teamStatus = 200, membersStatus = 200, contestsStatus = 200, contests = [] as ContestModel[],
  } = {}) => {
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(async (input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/teams/team") {
        return teamStatus === 200 ? Response.json({team}) : Response.json({message: "Team unavailable"}, {status: teamStatus});
      }
      if (url.pathname.endsWith("/me")) {
        return Response.json({user: null});
      }
      if (url.pathname.endsWith("/members")) {
        return membersStatus === 200 ? Response.json({members: [
          {permissions: {change_role: false, remove: false}, user_id: "alice", team_id: team.id, username: "alice", role: "maintainer", created_at: "2026-10-01"},
          {permissions: {change_role: false, remove: false}, user_id: "bob", team_id: team.id, username: "bob", role: "member", created_at: "2026-10-01"},
        ],
        pagination: {page_size: 50, total_items: 0, page: 1, total_pages: 2}}) : Response.json({message: "Members unavailable"}, {status: membersStatus});
      }
      if (url.pathname.endsWith("/contests")) {
        return contestsStatus === 200 ? Response.json({contests,
          pagination: {page_size: 50, total_items: 0, page: 1, total_pages: contests.length}})
          : Response.json({message: "Contests unavailable"}, {status: contestsStatus});
      }
      if (url.pathname.endsWith("/problems")) {
        return Response.json({problems: [], pagination: {page_size: 50, total_items: 0, page: 1, total_pages: 0}});
      }
      throw new Error(`Unexpected API request: ${url.pathname}`);
    }, {preconnect: () => {}}));
    restoreFetch = () => fetch.mockRestore();
    return fetch;
  };

  const renderPage = async () => {
    const view = renderRoute(<Page />, "/:slug/teams/:team_id", loader, "/school/teams/team");
    await waitFor(() => expect(view.getByRole("heading", {name: team.name})).toBeTruthy());
    return view;
  };

  it("manages direct grants in the team tabs and keeps contest links", async () => {
    const grants = new Set<string>();
    const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/teams/team") {
        return Response.json({team: {...team, permissions: {...team.permissions, manage: true}}});
      }
      if (url.pathname === "/api/organizations/school") {
        return Response.json({organization: {permissions: {manage_members: true}}});
      }
      if (url.pathname === "/api/organizations/school/access/team" && url.searchParams.get("team") === "true") {
        const contest = url.searchParams.get("contest") === "true";
        const id = contest ? "contest" : "problem";
        if (init?.method === "PATCH" && url.searchParams.get("resource_id") === id) {
          if (url.searchParams.get("grant") === "true") {
            grants.add(id);
          } else {
            grants.delete(id);
          }
          return new Response(null, {status: 200});
        }
        const grantedRole = contest ? "participant" : "viewer";
        const role = grants.has(id) ? grantedRole : "";
        return Response.json({more: false, items: [{id, role, title: id, contest_login: "round"}]});
      }
      throw new Error(`Unexpected request: ${url}`);
    }, {preconnect: () => {}}));
    restoreFetch = () => fetch.mockRestore();
    const view = renderRoute(<Page />, "/:slug/teams/:team_id", loader, "/school/teams/team#contests");
    const toggle = async (id: string, href: string) => {
      const control = await view.findByRole("switch", {name: `Доступ к «${id}»`}) as HTMLInputElement;
      expect(view.getByRole("link", {name: id}).getAttribute("href")).toBe(href);
      fireEvent.click(control);
      await waitFor(() => expect(control.checked).toBe(true));
      fireEvent.click(control);
      await waitFor(() => expect(control.checked).toBe(false));
    };
    await toggle("contest", "/school/round");
    fireEvent.click(view.getByRole("tab", {name: "Задачи"}));
    await toggle("problem", "/school/problems/problem");
  });

  it("shows active, past, upcoming and unscheduled contests with their destination links", async () => {
    mockApi({contests: [
      contest("Active", {start_time: "2000-01-01", end_time: "2999-01-01"}),
      contest("Past", {start_time: "2000-01-01", end_time: "2001-01-01"}),
      contest("Upcoming", {start_time: "2999-01-01"}),
      contest("Unscheduled"),
    ]});
    const view = await renderPage();
    fireEvent.click(view.getByRole("tab", {name: "Контесты"}));
    await waitFor(() => expect(view.getByRole("link", {name: "Active"})).toBeTruthy());
    for (const name of ["Active", "Past", "Upcoming", "Unscheduled"]) {
      expect(view.getByRole("link", {name}).getAttribute("href")).toBe(`/school/${name}`);
    }
    for (const status of ["Идёт", "Завершён", "Предстоящий", "Без расписания"]) {
      expect(view.getByText(status)).toBeTruthy();
    }
  });

  it("shows a roster authorization error instead of an empty roster", async () => {
    mockApi({membersStatus: 403});
    const view = await renderPage();
    await waitFor(() => expect(view.getByRole("heading", {name: "Доступ запрещён"})).toBeTruthy());
    expect(view.queryByText("Нет участников")).toBeNull();
  });

  it("shows a contest error instead of claiming there is no participation", async () => {
    mockApi({contestsStatus: 500});
    const view = await renderPage();
    fireEvent.click(view.getByRole("tab", {name: "Контесты"}));
    await waitFor(() => expect(view.getByRole("heading", {name: "Ошибка сервера"})).toBeTruthy());
    expect(view.queryByText("Нет привязанных контестов")).toBeNull();
  });

  for (const [status, title] of [[401, "Требуется авторизация"], [403, "Доступ запрещён"], [500, "Ошибка сервера"]] as const) {
    it(`renders the page error for HTTP ${status}`, async () => {
      mockApi({teamStatus: status});
      const view = renderRoute(<Page />, "/:slug/teams/:team_id", loader, "/school/teams/team");
      await waitFor(() => expect(view.getByRole("heading", {name: title})).toBeTruthy());
      expect(view.queryByRole("tab", {name: "Участники"})).toBeNull();
      if (status === 401) {
        expect(view.getByRole("link", {name: "Войти"}).getAttribute("href")).toBe("/auth/login?return_to=%2Fschool%2Fteams%2Fteam");
      }

    });
  }

  it("shows not-found for a missing team", async () => {
    mockApi({teamStatus: 404});
    const view = renderRoute(<Page />, "/:slug/teams/:team_id", loader, "/school/teams/team");
    await waitFor(() => expect(view.getByRole("heading", {name: "Страница не найдена"})).toBeTruthy());
  });
  for (const slug of ["@alice"]) {
    it(`rejects invalid organization slug ${slug} without fetching a team`, async () => {
      const fetch = mockApi();
      const view = renderRoute(<Page />, "/:slug/teams/:team_id", loader, `/${slug}/teams/${team.id}`);
      await waitFor(() => expect(view.getByRole("heading", {name: "Страница не найдена"})).toBeTruthy());
      expect(fetch.mock.calls.some(([url]) => String(url).includes("/teams/"))).toBe(false);
    });
  }
});
