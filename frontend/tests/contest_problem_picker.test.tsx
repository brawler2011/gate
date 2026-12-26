import "./setup-dom";

import {afterEach, describe, expect, it, spyOn} from "bun:test";
import React from "react";

import {ProblemsSection} from "@/components/contests/ProblemsSection";

import {cleanup, fireEvent, renderWithProviders, waitFor} from "./test-utils";

let restore: (() => void) | undefined;
afterEach(() => {
  cleanup();
  restore?.();
});

const mockApi = (handler: (url: URL, init?: RequestInit) => Response | Promise<Response>) => {
  const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(
    (input: RequestInfo | URL, init?: RequestInit) =>
      Promise.resolve(handler(new URL(String(input), "http://localhost"), init)),
    {preconnect: () => {}},
  ));
  restore = () => fetch.mockRestore();
  return fetch;
};

describe("Contest problem picker filters", () => {
  it("hides filter controls and raw query syntax by default", () => {
    mockApi((url) => {
      if (url.pathname.endsWith("/problems/tags")) {
        return Response.json([{id: "graphs", name: "Графы"}, {id: "dp", name: "ДП"}]);
      }
      if (url.pathname.endsWith("/booklets")) {
        return Response.json({booklets: []});
      }
      return Response.json({problems: []});
    });

    const view = renderWithProviders(
      <ProblemsSection orgLogin="org" contestLogin="round" contestId="contest" initialProblems={[]} ranking="icpc" />,
    );

    expect(view.getByRole("textbox", {name: "Поиск задачи"})).toBeTruthy();
    expect(view.getByRole("button", {name: "Фильтры"})).toBeTruthy();
    expect(view.getByRole("button", {name: "Добавить"})).toBeTruthy();

    expect(view.queryByLabelText("Алгоритмы")).toBeNull();
    expect(view.queryByLabelText("Сложность от")).toBeNull();
    expect(view.queryByLabelText("Любой тег")).toBeNull();
    expect(view.queryByText(/tag:graphs/)).toBeNull();
  });

  it("opens filters popover, updates search results, shows active count and removable chips when closed, and resets", async () => {
    const requests: URL[] = [];
    mockApi((url) => {
      if (url.pathname.endsWith("/problems/tags")) {
        return Response.json([{id: "graphs", name: "Графы"}, {id: "dp", name: "ДП"}]);
      }
      if (url.pathname.endsWith("/problems")) {
        requests.push(url);
        return Response.json({
          problems: [{id: "p1", title: "Кратчайший путь", difficulty: 1500, tags: ["graphs"]}],
        });
      }
      if (url.pathname.endsWith("/booklets")) {
        return Response.json({booklets: []});
      }
      return Response.json({});
    });

    const view = renderWithProviders(
      <ProblemsSection orgLogin="org" contestLogin="round" contestId="contest" initialProblems={[]} ranking="icpc" />,
    );

    // Open filters panel
    fireEvent.click(view.getByRole("button", {name: "Фильтры"}));

    const tagsInput = await view.findByRole("textbox", {name: "Алгоритмы"});
    await waitFor(() => expect((tagsInput as HTMLInputElement).disabled).toBe(false));
    fireEvent.click(tagsInput);
    const graphOptions = await view.findAllByRole("option", {name: "Графы · graphs"});
    fireEvent.click(graphOptions[0]);

    const minInput = view.getByLabelText("Сложность от");
    fireEvent.keyDown(minInput, {key: "ArrowUp"});
    const maxInput = view.getByLabelText("До");
    fireEvent.keyDown(maxInput, {key: "ArrowUp"});
    fireEvent.keyDown(maxInput, {key: "ArrowUp"});

    // Button reflects active filter count (1 tag + 1 difficulty range = 2)
    await waitFor(() => expect(view.getByRole("button", {name: "Фильтры · 2"})).toBeTruthy());

    // Changing filters immediately queries /problems
    await waitFor(() => {
      const last = requests.at(-1);
      expect(last?.searchParams.get("tags")).toBe("graphs");
      expect(last?.searchParams.get("difficulty_min")).toBe("100");
      expect(last?.searchParams.get("difficulty_max")).toBe("200");
    });

    const filterButton = view.getByRole("button", {name: "Фильтры · 2"});

    // Close the popover
    fireEvent.click(filterButton);
    await waitFor(() => expect(view.queryByLabelText("Сложность от")).toBeNull());

    // Active filters remain visible as removable chips while panel is closed
    expect(view.getByText("Графы")).toBeTruthy();
    expect(view.getByText("Сложность: 100–200")).toBeTruthy();

    // Remove the difficulty chip directly
    fireEvent.click(view.getByRole("button", {name: "Убрать фильтр «Сложность: 100–200»"}));
    await waitFor(() => expect(view.getByRole("button", {name: "Фильтры · 1"})).toBeTruthy());
    expect(view.queryByText("Сложность: 100–200")).toBeNull();

    // Reopen panel and reset all filters in one click
    fireEvent.click(view.getByRole("button", {name: "Фильтры · 1"}));
    fireEvent.click(await view.findByRole("button", {name: "Сбросить"}));

    await waitFor(() => expect(view.getByRole("button", {name: "Фильтры"})).toBeTruthy());
    expect(view.queryByText("Графы")).toBeNull();
  });
});
