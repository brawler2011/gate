import {MantineProvider} from "@mantine/core";
import {afterAll, afterEach, beforeAll, describe, expect, it} from "bun:test";
import React from "react";
import {renderToString} from "react-dom/server";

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

  it("renders problem title, letter and limits correctly", () => {
    const {container} = renderWithProviders(
      <Problem
        problem={sampleProblem}
        letter="A"
        problemId="prob-1"
        orgLogin="testorg"
      />
    );

    expect(container.textContent).toContain("A. A + B Problem");
    expect(container.textContent).toContain("1 сек");
    expect(container.textContent).toContain("256 МБ");
    expect(container.textContent).toContain("2 2");
    expect(container.textContent).toContain("4");
    expect(container.textContent).toContain("Calculate");
  });

  it("hides all statements and samples for participants while preserving manager access", () => {
    const view = renderWithProviders(<Problem problem={sampleProblem} hideStatements />);
    expect(view.getByText("Условия задач скрыты")).toBeTruthy();
    expect(view.container.textContent).not.toContain("Calculate");
    expect(view.container.querySelector("pre")).toBeNull();
    view.rerender(<Problem problem={sampleProblem} hideStatements isManager orgLogin="school" />);
    expect(view.queryByText("Условия задач скрыты")).toBeNull();
    expect(view.container.textContent).toContain("Calculate");
    expect(view.container.querySelector("a")).toBeNull();
    view.rerender(<Problem problem={{...sampleProblem, permissions: {edit_problem: true}}} hideStatements isManager orgLogin="school" />);
    expect(view.container.querySelector("a")?.getAttribute("href")).toBe("/school/problems/prob-1");
  });

  it("renders all samples verbatim and omits empty sections", () => {
    const view = renderWithProviders(<Problem problem={{...sampleProblem,
      input_format: "", output_format: "", notes: "",
      samples: [{input: "1 2\n3", output: "6\n"}, {input: "0 0", output: "0"}],
    }} />);
    expect(Array.from(view.container.querySelectorAll("pre")).map((node) => node.textContent)).toEqual([
      "1 2\n3", "6\n", "0 0", "0",
    ]);
    expect(view.queryByRole("heading", {name: "Входные данные"})).toBeNull();
    expect(view.queryByText("Примечание")).toBeNull();
  });

  it("server renders the decomposed content without requiring client effects", () => {
    const html = renderToString(<MantineProvider><Problem problem={sampleProblem} letter="B" /></MantineProvider>);
    expect(html.replaceAll("<!-- -->", "")).toContain("B. A + B Problem");
    expect(html).toContain("Calculate");
    expect(html).toContain("2 2");
  });

  it("renders statement math once when the page rerenders", () => {
    const problem = {...sampleProblem, legend: '<p><span class="math inline">\\(x^2\\)</span></p><p class="image"><img src="a.jpg"/></p>'};
    const view = renderWithProviders(<React.StrictMode><Problem problem={problem} assetUrl={() => "/a"} /></React.StrictMode>);
    view.rerender(<React.StrictMode><Problem problem={problem} assetUrl={() => "/a"} /></React.StrictMode>);
    expect(view.container.querySelector("annotation")?.textContent).toBe("x^2");
  });

  it("renders and replaces statement math after client updates", () => {
    const view = renderWithProviders(<Problem problem={{...sampleProblem, legend: '<p><span class="math inline">\\(x^2\\)</span></p>'}} />);
    expect(view.container.querySelector(".katex")).toBeTruthy();
    view.rerender(<Problem problem={{...sampleProblem, legend: '<p><span class="math inline">\\(y^3\\)</span></p>'}} />);
    expect(view.container.querySelector(".katex")).toBeTruthy();
    expect(view.container.querySelector(".katex")?.textContent).toContain("y");
  });

  it("shows only package images, by asset name", () => {
    const hashes: Record<string, string> = {"pic.png": "aa", "my pic.png": "bb", "a&b.png": "cc", "plot.png": "dd", "tree.pdf": "ee"};
    const view = renderWithProviders(<Problem
      problem={{...sampleProblem, legend: '<p><img src="pic.png" alt="a"/><img src="my pic.png"/><img src="a&amp;b.png"/><img src="plot.png"/><img src="missing.png" alt="d"/><img src="tree.pdf"/></p>'}}
      assetUrl={(name) => hashes[name] && `/assets/${hashes[name]}`}
    />);
    const sources = Array.from(view.container.querySelectorAll("img")).map((img) => img.getAttribute("src"));
    expect(sources).toEqual(["/assets/aa", "/assets/bb", "/assets/cc", "/assets/dd", null]);
    expect(view.getByRole("link", {name: "tree.pdf"}).getAttribute("href")).toBe("/assets/ee");
  });

});
