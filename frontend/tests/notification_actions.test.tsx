import "./setup-dom";

import {notifications} from "@mantine/notifications";
import {afterEach, expect, it, spyOn} from "bun:test";

import {NotificationsClient} from "@/pages/notifications/NotificationsClient";

import {cleanup, fireEvent, renderWithProviders, waitFor} from "./test-utils";

afterEach(cleanup);

it.each([
  {type: "org_invitation", data: {invitation_id: "invite"}, button: "Принять",
    path: "/invitations/invite", body: {status: "accepted"}},
  {type: "contest_invitation", data: {invitation_id: "invite"}, button: "Отклонить",
    path: "/invitations/invite", body: {status: "declined"}},
  {type: "org_join_request", data: {request_id: "req", organization_login: "school"}, button: "Одобрить",
    path: "/organizations/school/requests/req", body: {status: "approved", role: "member"}},
  {type: "org_join_request", data: {request_id: "req", organization_login: "school"}, button: "Отклонить",
    path: "/organizations/school/requests/req", body: {status: "rejected"}},
  {type: "contest_join_request", data: {request_id: "req", contest_id: "round"}, button: "Одобрить",
    path: "/contests/round/requests/req", body: {status: "approved"}},
  {type: "contest_join_request", data: {request_id: "req", contest_id: "round"}, button: "Отклонить",
    path: "/contests/round/requests/req", body: {status: "rejected"}},
])("resolves $type via $button and refreshes the notification", async ({type, data, button, path, body}) => {
  const toast = spyOn(notifications, "show").mockReturnValue("notice");
  let resolved = false;
  const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://localhost");
    if (init?.method === "PATCH") {
      expect(url.pathname).toBe("/api" + path);
      expect(JSON.parse(String(init.body))).toEqual(body);
      resolved = true;
      return new Response(null, {status: 204});
    }
    if (url.pathname.endsWith("/read")) {
      return new Response(null, {status: 204});
    }
    return Response.json({
      notifications: [{id: "notice", type, data: {...data, resolved}, created_at: "2026-01-01", title: "Test"}],
      pagination: {page: 1, total_pages: 1, total_items: 1, page_size: 20},
    });
  }, {preconnect: () => {}}));
  try {
    const view = renderWithProviders(<NotificationsClient />);
    fireEvent.click(await view.findByText(button));
    await waitFor(() => expect(view.getByText("Обработано")).toBeTruthy());
    expect(view.queryByText(button)).toBeNull();
  } finally {
    fetch.mockRestore();
    toast.mockRestore();
  }
});
