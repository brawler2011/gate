import "./setup-dom";

import {notifications} from "@mantine/notifications";
import {afterAll, afterEach, beforeAll, describe, expect, it, spyOn} from "bun:test";
import React from "react";

import {ContestTeamsManagement} from "@/components/contests/ContestTeamsManagement";
import {OrgMembersManagement} from "@/components/orgs/OrgMembersManagement";
import {TeamMembersManagement} from "@/components/orgs/TeamMembersManagement";
import TeamsPage, {loader as teamsLoader} from "@/pages/orgs/teams/TeamsPage";

import {act, cleanup, fireEvent, renderRoute, renderWithProviders, setupDOMEnvironment, waitFor, within, problemResponse} from "./test-utils";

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
      (input: RequestInfo | URL, init?: RequestInit) => handler(new URL(String(input).replace(/^\/api/, ""), "http://localhost"), init), {preconnect: () => {}}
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

  it("requires confirmation and keeps the team until deletion succeeds", async () => {
    const view = renderTeams(false, true);
    const open = await view.findByTitle("Удалить команду");
    expect(view.queryByTitle("Переименовать команду")).toBeNull();
    fireEvent.click(open);
    const dialog = await view.findByRole("dialog");
    expect(dialog.textContent).toContain("Alpha");
    expect(dialog.textContent).toContain("связи с контестами");
    fireEvent.click(within(dialog).getByText("Отмена"));
    expect(view.getByRole("link", {name: "Alpha"})).toBeTruthy();
    fireEvent.click(open);
    fireEvent.click(await view.findByText("Удалить"));
    await view.findByText("Недостаточно прав");
    expect(view.getByRole("link", {name: "Alpha"})).toBeTruthy();
    fireEvent.click(view.getByText("Удалить"));
    await view.findByText("Команды не найдены");
    expect(view.queryByRole("link", {name: "Alpha"})).toBeNull();
  });

  it("saves a team role directly from the member row", async () => {
    let role = "member";
    mockFetch(async (url, init) => {
      if (init?.method === "PATCH" && url.pathname === "/teams/team/members" && url.searchParams.get("user_id") === "alice-id") {
        role = url.searchParams.get("role") ?? role;
        return new Response(null, {status: 200});
      }
      return Response.json({
        members: [{user_id: "alice-id", username: "alice", role, permissions: {change_role: true}}],
        pagination: {page: 1, page_size: 50, total_items: 1, total_pages: 1},
      });
    });
    const view = renderWithProviders(<TeamMembersManagement teamId="team" />);
    const input = await view.findByLabelText("Роль @alice", {selector: "input"});
    fireEvent.click(input);
    fireEvent.click(await view.findByRole("option", {name: "Организатор"}));
    await waitFor(() => expect(view.getByDisplayValue("Организатор")).toBe(input));
  });

  it("adds the selected username using its ID", async () => {
    let member = false;
    mockFetch(async (url, init) => {
      if (url.pathname === "/users") {
        return Response.json({users: [{id: "user-id", username: "alice"}]});
      }
      if (init?.method === "POST") {
        member = url.pathname === "/teams/team/members" && url.searchParams.get("user_id") === "user-id";
        return new Response(null, {status: 200});
      }
      return Response.json({
        members: member ? [{user_id: "user-id", username: "alice", role: "member", permissions: {}}] : [],
        pagination: {page: 1, page_size: 50, total_items: Number(member), total_pages: 1},
      });
    });
    const view = renderWithProviders(<TeamMembersManagement teamId="team" />);
    const input = view.getByPlaceholderText("Поиск пользователя...");
    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "ali"}});
    fireEvent.keyUp(input, {key: "i", code: "KeyI"});
    fireEvent.click(await view.findByRole("option", {name: "alice"}));
    expect(view.getByDisplayValue("alice")).toBe(input);
    fireEvent.click(view.getByRole("button", {name: "Добавить"}));
    expect(await view.findByText("@alice")).toBeTruthy();
  });

  it.each([false, true])("keeps contest team deletion behavior with failure=%s", async (failure) => {
    let deleted = false;
    mockFetch(async (_url, init) => {
      if (init?.method === "DELETE") {
        if (failure) {
          return problemResponse(403, "Denied");
        }
        deleted = true;
        return new Response(null, {status: 204});
      }
      return Response.json({teams: deleted ? [] : [{permissions: {change_role: true, remove: true}, team_id: "team", team_name: "Team A", contest_role: "participant"}]});
    });
    const view = renderWithProviders(<ContestTeamsManagement contestId="contest" />);
    expect(view.queryByText("Team A")).toBeNull();
    expect((view.getByRole("button", {name: "Добавить"}) as HTMLButtonElement).disabled).toBe(true);
    await waitFor(() => expect(view.getByText("Team A")).toBeTruthy());
    const row = view.getByText("Team A").closest("tr")!;
    await act(async () => {
      fireEvent.click(within(row).getAllByRole("button")[1]);
    });
    if (failure) {
      expect(view.getByText("Team A")).toBeTruthy();
      expect(notification).toHaveBeenCalledWith(expect.objectContaining({message: "Недостаточно прав", color: "red"}));
    } else {
      await waitFor(() => expect(view.getByText("Нет команд. Добавьте команды для привязки к контесту")).toBeTruthy());
    }
  });

  it.each([false, true])("loads organization tabs and preserves removal behavior with failure=%s", async (failure) => {
    let removed = false;
    mockFetch(async (url, init) => {
      if (init?.method === "DELETE") {
        if (failure) {
          return problemResponse(403, "Denied");
        }
        removed = true;
        return new Response(null, {status: 204});
      }
      if (url.pathname.endsWith("/invitations")) {
        return Response.json({invitations: []});
      }
      if (url.pathname.endsWith("/requests")) {
        return Response.json({requests: []});
      }
      return Response.json({members: [
        {permissions: {change_role: false, remove: false}, user_id: "owner", username: "owner", role: "owner", created_at: "2026-01-01"},
        ...removed ? [] : [{permissions: {change_role: true, remove: true}, user_id: "user", username: "alice", role: "member", created_at: "2026-01-01"}],
      ], pagination: {page: 1, page_size: 50, total_items: removed ? 1 : 2, total_pages: 1}});
    });
    const view = renderWithProviders(<OrgMembersManagement orgLogin="org" canManageMembers />);
    await waitFor(() => expect(view.getByText("@alice")).toBeTruthy());
    expect(within(view.getByText("@owner").closest("tr")!).queryByRole("button", {name: "Удалить из организации"})).toBeNull();
    await act(async () => {
      fireEvent.click(within(view.getByText("@alice").closest("tr")!).getByRole("button", {name: "Удалить из организации"}));
    });
    if (failure) {
      await waitFor(() => expect(notification).toHaveBeenCalledWith(expect.objectContaining({message: "Недостаточно прав", color: "red"})));
      expect(view.getByText("@alice")).toBeTruthy();
    } else {
      await waitFor(() => expect(view.queryByText("@alice")).toBeNull());
    }
    fireEvent.click(view.getByRole("tab", {name: "Приглашения"}));
    expect(view.getByText("Нет активных приглашений")).toBeTruthy();
    fireEvent.click(view.getByRole("tab", {name: "Заявки"}));
    expect(view.getByText("Нет активных заявок на вступление")).toBeTruthy();
  });

  it.each([false, true])("updates contest roles with failure=%s", async (failure) => {
    let role = "participant";
    mockFetch(async (url, init) => {
      if (init?.method === "PATCH") {
        if (failure) {
          return problemResponse(403, "Denied");
        }
        role = url.searchParams.get("role") ?? role;
        return new Response(null, {status: 204});
      }
      return Response.json({teams: [{permissions: {change_role: true, remove: true}, team_id: "team", team_name: "Team A", contest_role: role}]});
    });
    const view = renderWithProviders(<ContestTeamsManagement contestId="contest" />);
    await waitFor(() => expect(view.getByText("Team A")).toBeTruthy());
    fireEvent.click(within(view.getByText("Team A").closest("tr")!).getAllByRole("button")[0]);
    fireEvent.click(view.getByRole("textbox", {name: "Новая роль"}));
    fireEvent.click(view.getByRole("option", {name: "Модератор"}));
    await act(async () => {
      fireEvent.click(view.getByRole("button", {name: "Применить"}));
    });
    if (failure) {
      await waitFor(() => expect(notification).toHaveBeenCalledWith(expect.objectContaining({message: "Недостаточно прав"})));
    } else {
      await waitFor(() => expect(within(view.getByText("Team A").closest("tr")!).getByText("Модератор")).toBeTruthy());
    }
  });

  it.each(["approve", "reject", "cancel"])("refreshes the correct organization collections after %s", async (action) => {
    let changed = false;
    mockFetch(async (url, init) => {
      if (init?.method !== "GET") {
        changed = true;
        return new Response(null, {status: 204});
      }
      if (url.pathname.endsWith("/invitations")) {
        return Response.json({invitations: changed ? [] : [{id: "invite", username: "invited", role: "member", created_at: "2026-01-01", inviter_username: "owner"}]});
      }
      if (url.pathname.endsWith("/requests")) {
        return Response.json({requests: changed ? [] : [{id: "request", username: "alice", created_at: "2026-01-01"}]});
      }
      return Response.json({members: changed && action === "approve" ? [{permissions: {change_role: true, remove: true}, user_id: "user", username: "alice", role: "member", created_at: "2026-01-01"}] : [],
        pagination: {page: 1, page_size: 50, total_items: 1, total_pages: 1}});
    });
    const view = renderWithProviders(<OrgMembersManagement orgLogin="org" canManageMembers />);
    fireEvent.click(view.getByRole("tab", {name: new RegExp(action === "cancel" ? "Приглашения" : "Заявки")}));
    await waitFor(() => expect(view.getByText(action === "cancel" ? "@invited" : "@alice")).toBeTruthy());
    await act(async () => {
      fireEvent.click(view.getByRole("button", {name: {cancel: "Отменить", approve: "Одобрить", reject: "Отклонить"}[action]}));
    });
    if (action === "approve") {
      await act(async () => {
        fireEvent.click(view.getByRole("button", {name: "Подтвердить"}));
      });
    }
    await waitFor(() => expect(notification).toHaveBeenCalled());
    await waitFor(() => expect(view.getByText(action === "cancel" ? "Нет активных приглашений" : "Нет активных заявок на вступление")).toBeTruthy());
    if (action === "approve") {
      fireEvent.click(view.getByRole("tab", {name: /Участники/}));
      expect(view.getByText("@alice")).toBeTruthy();
    }
  });

  it("adds a searched team as participant, clears selection and refreshes the list", async () => {
    let added: {
      permissions: {change_role: boolean; remove: boolean}; team_id: string; team_name: string; contest_role: string;
    } | undefined;
    mockFetch(async (url, init) => {
      if (init?.method === "POST") {
        const teamId = url.searchParams.get("team_id");
        if (teamId !== "team") {
          return problemResponse(404, "Unknown team");
        }
        added = {permissions: {change_role: true, remove: true}, team_id: teamId, team_name: "Team A", contest_role: url.searchParams.get("role") ?? ""};
        return new Response(null, {status: 204});
      }
      if (url.pathname === "/teams") {
        return Response.json({teams: [{id: "team", name: "Team A"}]});
      }
      return Response.json({teams: added ? [added] : []});
    });
    const view = renderWithProviders(<ContestTeamsManagement contestId="contest" orgId="org-id" />);
    await waitFor(() => expect(view.getByText("Нет команд. Добавьте команды для привязки к контесту")).toBeTruthy());
    const input = view.getByPlaceholderText("Поиск команды по названию...");
    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "Team"}});
    fireEvent.keyUp(input, {key: "m", code: "KeyM"});
    await waitFor(() => expect(view.getByRole("option", {name: "Team A"})).toBeTruthy());
    fireEvent.click(view.getByRole("option", {name: "Team A"}));
    await act(async () => {
      fireEvent.click(view.getByRole("button", {name: "Добавить"}));
    });
    await waitFor(() => expect(view.getByText("Team A")).toBeTruthy());
    expect(within(view.getByText("Team A").closest("tr")!).getByText("Участник")).toBeTruthy();
    expect((input as HTMLInputElement).value).toBe("");
    expect((view.getByRole("button", {name: "Добавить"}) as HTMLButtonElement).disabled).toBe(true);
  });

  it.each([false, true])("invites searched users with failure=%s", async (failure) => {
    let invited: {id: string; username: string; role: string; created_at: string; inviter_username: string} | undefined;
    mockFetch(async (url, init) => {
      if (init?.method === "POST") {
        if (failure) {
          return problemResponse(403, "Denied");
        }
        const body = JSON.parse(String(init.body)) as {user_id: string; role: string};
        if (body.user_id !== "user") {
          return problemResponse(404, "Unknown user");
        }
        invited = {id: "invite", username: "alice", role: body.role, created_at: "2026-01-01", inviter_username: "owner"};
        return new Response(null, {status: 204});
      }
      if (url.pathname === "/users") {
        return Response.json({users: [{id: "user", username: "alice"}]});
      }
      if (url.pathname.endsWith("/members")) {
        return Response.json({members: [], pagination: {page: 1, page_size: 50, total_items: 1, total_pages: 1}});
      }
      if (url.pathname.endsWith("/requests")) {
        return Response.json({requests: []});
      }
      return Response.json({invitations: invited ? [invited] : []});
    });
    const view = renderWithProviders(<OrgMembersManagement orgLogin="org" canManageMembers />);
    fireEvent.click(view.getByRole("button", {name: "Пригласить"}));
    const input = await view.findByPlaceholderText("Введите имя пользователя...");
    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "alice"}});
    fireEvent.keyUp(input, {key: "e", code: "KeyE"});
    await waitFor(() => expect(view.getByRole("option", {name: "alice"})).toBeTruthy());
    fireEvent.click(view.getByRole("option", {name: "alice"}));
    await act(async () => {
      fireEvent.click(view.getByRole("button", {name: "Отправить приглашение"}));
    });
    await waitFor(() => expect(notification).toHaveBeenCalled());
    if (failure) {
      await waitFor(() => expect(notification).toHaveBeenCalledWith(expect.objectContaining({message: "Недостаточно прав", color: "red"})));
      expect(view.getByRole("dialog")).toBeTruthy();
    } else {
      fireEvent.click(view.getByRole("tab", {name: /Приглашения/}));
      await waitFor(() => expect(view.getByText("@alice")).toBeTruthy());
      expect(within(view.getByText("@alice").closest("tr")!).getByText("Участник")).toBeTruthy();
    }
  });

});
