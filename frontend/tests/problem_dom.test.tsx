import {afterAll, afterEach, beforeAll, describe, expect, it} from "bun:test";
import React from "react";

import {Problem} from "@/components/problems/Problem";

import {cleanup, renderWithProviders, setupDOMEnvironment} from "./test-utils";

describe("Problem Component DOM baseline test", () => {
  let cleanupDOM: () => void;

  beforeAll(() => {
    cleanupDOM = setupDOMEnvironment();
  });

  afterEach(cleanup);

  afterAll(() => {
    cleanupDOM();
  });

  const sampleProblem = {
    id: "prob-1",
    title: "A + B Problem",
    time_limit: 1000,
    memory_limit: 256,
    legend: "Calculate $A + B$",
    input_format: "Two integers",
    output_format: "Single sum integer",
    notes: "Note 1",
    scoring: "100 points",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    samples: [
      {
        input: "2 2",
        output: "4",
      },
    ],
  };

  it("renders statement math once when the page rerenders", () => {
    const problem = {...sampleProblem, legend: '<p><span class="math inline">\\(x^2\\)</span></p><p class="image"><img src="a.jpg"/></p>'};
    const view = renderWithProviders(<React.StrictMode><Problem problem={problem} assetUrl={() => "/a"} /></React.StrictMode>);
    view.rerender(<React.StrictMode><Problem problem={problem} assetUrl={() => "/a"} /></React.StrictMode>);
    expect(view.container.querySelector("annotation")?.textContent).toBe("x^2");
  });

});
