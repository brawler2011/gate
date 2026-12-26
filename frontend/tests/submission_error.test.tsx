import "./setup-dom";

import {MantineProvider} from "@mantine/core";
import {Notifications, notifications} from "@mantine/notifications";
import {afterEach, expect, it} from "bun:test";
import React from "react";

import {showSubmissionError} from "@/components/submissions/showSubmissionError";
import {problemMessage} from "@/lib/problemText";

import {act, cleanup, render} from "./test-utils";

afterEach(() => {
  cleanup();
  notifications.clean();
});

it("links a duplicate to the original submission outside the router", async () => {
  const id = "12345678-1234-4321-8123-123456789abc";
  const error = {type: "about:blank", title: "Conflict", status: 409, code: "duplicate_submission", request_id: "", params: {submission_id: id}} as const;
  const view = render(<MantineProvider env="test"><Notifications /></MantineProvider>);
  act(() => showSubmissionError(error));
  const link = await view.findByRole("link", {name: "#12345678"});
  expect(link.getAttribute("href")).toBe(`/submissions/${id}`);
  expect(link.parentElement?.textContent).toBe("Дубликат посылки #12345678");
  expect(problemMessage(error)).toBe("Дубликат посылки #12345678");
  expect(problemMessage({...error, params: {submission_id: ""}})).toBe("Дубликат посылки");
});
