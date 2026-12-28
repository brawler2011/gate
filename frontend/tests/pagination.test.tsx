import {afterEach, describe, expect, it, spyOn} from "bun:test";
import React from "react";

import {ProblemsSection} from "@/components/contests/ProblemsSection";

import {cleanup, fireEvent, renderWithProviders, requestInit, requestUrl, waitFor} from "./test-utils";

import type {ContestProblemListItemModel} from "@/contracts/core/v1/schema";

let restore: (() => void) | undefined;
afterEach(() => {
  cleanup();
  restore?.();
});

const pagination = (page: number, items = 101) => ({
  page, page_size: 50, total_items: items, total_pages: Math.ceil(items / 50),
});
const mockApi = (handler: (url: URL, init?: RequestInit) => Response | Promise<Response>) => {
  const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
    async (input: RequestInfo | URL, init?: RequestInit) =>
      handler(new URL(requestUrl(input), "http://localhost"), await requestInit(input, init)),
    {preconnect: () => {}},
  ));
  restore = () => fetch.mockRestore();
  return fetch;
};

const history = (page: number) => ({
  packages: Array.from({length: page < 3 ? 50 : 1}, (_, i) => {
    const revision = 101 - (page - 1) * 50 - i;
    return {
      id: `package-${revision}`, problem_id: "problem", build_id: `build-${revision}`, revision,
      created_at: "2026-01-01T00:00:00Z", package_hash: `${String(revision).padStart(8, "0")}${"a".repeat(56)}`,
    };
  }),
  pagination: pagination(page),
});

describe("List pagination through production components", () => {
  it("keeps an old package reachable across pages with retryable errors", async () => {
    let secondAttempts = 0;
    let submitted: string | null = null;
    mockApi((url, init) => {
      if (url.pathname.endsWith("/problems/tags")) {
        return Response.json([]);
      }
      if (url.pathname.endsWith("/packages")) {
        const page = Number(url.searchParams.get("page"));
        if (page === 2 && secondAttempts++ === 0) {
          return Response.json({message: "Retry history"}, {status: 500});
        }
        return Response.json(history(page));
      }
      if (init?.method === "POST") {
        submitted = url.searchParams.get("package_id");
        return new Response(null, {status: 204});
      }
      if (url.pathname.endsWith("/booklets")) {
        return Response.json({booklets: []});
      }
      return Response.json({});
    });
    const problem = {permissions: {submit: false, manage: true, edit_problem: false}, problem_id: "problem", title: "Example", position: 0, time_limit: 1000, memory_limit: 256} as ContestProblemListItemModel;
    const view = renderWithProviders(<ProblemsSection orgLogin="org" contestLogin="round" contestId="contest" initialProblems={[problem]} ranking="icpc" />);
    fireEvent.click(view.getByRole("button", {name: "Заменить пакет Example"}));
    await waitFor(() => expect(view.getByRole("button", {name: "Ещё"})).toBeTruthy());
    fireEvent.click(view.getByRole("button", {name: "Ещё"}));
    await waitFor(() => expect(view.getByRole("button", {name: "Повторить загрузку"})).toBeTruthy());
    fireEvent.click(view.getByRole("button", {name: "Повторить загрузку"}));
    await waitFor(() => expect(view.getByRole("button", {name: "Ещё"})).toBeTruthy());
    fireEvent.click(view.getByRole("button", {name: "Ещё"}));
    const input = await view.findByRole("textbox", {name: "Выберите версию пакета"});
    fireEvent.click(input);
    fireEvent.click(await view.findByRole("option", {name: /00000001 /}));
    fireEvent.click(view.getByRole("button", {name: "Обновить пакет на контесте"}));
    await waitFor(() => expect(submitted).toBe("package-1"));
  });
});
