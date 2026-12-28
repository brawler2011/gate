import {readFileSync} from "node:fs";
import {resolve} from "node:path";

import {expect, test} from "bun:test";

import {judgeLanguageLoaders} from "@/lib/codeLanguages";

test("codeLanguages covers every syntax in judge/langs.toml", () => {
  const toml = readFileSync(resolve(import.meta.dir, "../../judge/langs.toml"), "utf8");
  const syntaxes = [...new Set([...toml.matchAll(/^\s*syntax\s*=\s*"([^"]+)"/gm)].map((m) => m[1]))].sort();
  expect(Object.keys(judgeLanguageLoaders).sort()).toEqual(syntaxes);
});
