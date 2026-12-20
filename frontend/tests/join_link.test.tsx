import "./setup-dom";

import {afterEach, expect, it} from "bun:test";
import React from "react";

import {JoinLinkCard} from "@/components/shared/JoinLinkCard";

import {cleanup, fireEvent, renderWithProviders, waitFor} from "./test-utils";

afterEach(cleanup);

it("enables a join link, replaces its URL and hides it after revocation", async () => {
  let generation = 0;
  let active = false;
  const view = renderWithProviders(<JoinLinkCard queryKey={["join-link"]} description="Вступить без приглашения"
    load={async () => ({})}
    reset={async () => {
      active = true;
      return {token: String(++generation)};
    }}
    disable={async () => {
      active = false;
    }} />);
  const toggle = view.getByRole("switch", {name: "Ссылка для вступления"}) as HTMLInputElement;
  await waitFor(() => expect(toggle.disabled).toBe(false));
  fireEvent.click(toggle);
  await view.findByDisplayValue(/\/join\/1$/);
  expect(toggle.checked).toBe(true);
  fireEvent.click(view.getByRole("button", {name: "Заменить ссылку"}));
  await view.findByDisplayValue(/\/join\/2$/);
  fireEvent.click(toggle);
  await waitFor(() => expect(toggle.checked).toBe(false));
  expect(view.queryByRole("textbox")).toBeNull();
  expect(active).toBe(false);
});
