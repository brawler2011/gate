import {describe, expect, it} from "bun:test";

import {parseTestScript} from "@/components/workshop/tests/testScript";

describe("parseTestScript", () => {
  const gens = new Set(["gen_rand", "shuffle"]);

  it("expands ranges, pipelines, and file redirects while skipping comments", () => {
    const res = parseTestScript(
      [
        "# small tests",
        "gen_rand 100 {1..3}",
        "gen_rand 500 | shuffle {10..11} > out.in",
      ].join("\n"),
      gens,
    );
    expect(res.errors).toEqual([]);
    expect(res.tests).toHaveLength(5);
    expect(res.tests[0]?.steps).toEqual([{generator: "gen_rand", args: ["100", "1"]}]);
    expect(res.tests[2]?.steps).toEqual([{generator: "gen_rand", args: ["100", "3"]}]);
    expect(res.tests[3]).toEqual({
      line: 3,
      steps: [
        {generator: "gen_rand", args: ["500"]},
        {generator: "shuffle", args: ["10"]},
      ],
      file: "out.in",
    });
  });

  it("reports unknown generators and malformed syntax", () => {
    const res = parseTestScript("missing_gen 1\ngen_rand 1 | \ngen_rand 1 >", gens);
    expect(res.tests).toHaveLength(0);
    expect(res.errors).toHaveLength(3);
    expect(res.errors.map((e) => e.line)).toEqual([1, 2, 3]);
  });
});
