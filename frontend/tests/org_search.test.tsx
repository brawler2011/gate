import "./setup-dom";

import {afterEach, expect, it, spyOn} from "bun:test";
import React from "react";

import {bankParams} from "@/lib/bankSearch";
import Page from "@/pages/orgs/problems/ProblemsPage";

import {act, cleanup, fireEvent, renderRoute, waitFor} from "./test-utils";

afterEach(cleanup);

it("preserves typing across a delayed reset and taxonomy response", async () => {
  const tags = Promise.withResolvers<Response>();
  const fetch = spyOn(globalThis, "fetch").mockImplementation(Object.assign(() => tags.promise, {preconnect: () => {}}));
  const reset = Promise.withResolvers<void>();
  const searches: string[] = [];
  try {
    const view = renderRoute(<Page />, "/:slug/problems", async ({request}) => {
      const applied = bankParams(Object.fromEntries(new URL(request.url).searchParams));
      searches.push(applied.search);
      if (!applied.search) {
        await reset.promise;
      }
      return {orgData: {organization: {login: "school", permissions: {create: false}}}, applied};
    }, "/school/problems?search=old");
    const input = await view.findByDisplayValue("old");
    fireEvent.click(view.getByText("Сбросить"));
    fireEvent.focus(input);
    fireEvent.change(input, {target: {value: "g"}});
    fireEvent.keyUp(input, {key: "g", code: "KeyG"});
    await act(async () => {
      reset.resolve();
      tags.resolve(Response.json([{id: "graphs", name: "Графы"}]));
    });
    expect(view.getByDisplayValue("g")).toBe(input);
    fireEvent.change(input, {target: {value: "graphs"}});
    fireEvent.keyUp(input, {key: "s", code: "KeyS"});
    fireEvent.submit(input.closest("form")!);
    await waitFor(() => expect(searches.at(-1)).toBe("graphs"));
    expect(view.getByDisplayValue("graphs")).toBe(input);
  } finally {
    fetch.mockRestore();
  }
});
