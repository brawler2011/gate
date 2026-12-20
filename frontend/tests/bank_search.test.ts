import {expect, it} from "bun:test";

import {bankQuery, bankSuggestions, emptyBankSelection} from "../lib/bankSearch";

const taxonomy = [
  {id: "graphs", name: "Графы"},
  {id: "dynamic-programming", name: "Динамическое программирование", aliases: ["дп", "dp"]},
];

it("sends only free text to the encoder and combines qualifiers with the form", () => {
  const filters = {...emptyBankSelection, tags: ["trees"], any_tag: true};
  const query = bankQuery("tag:graphs путь -tag:dp через реку difficulty:1400..1800 tag:Графы", filters, taxonomy);
  expect(query.error).toBeUndefined();
  expect(query.params).toEqual({
    search: "путь через реку", tags: ["trees", "graphs"], exclude_tags: ["dynamic-programming"],
    any_tag: true, difficulty_min: 1400, difficulty_max: 1800,
  });
  expect(filters.tags).toEqual(["trees"]);
});

it("supports exact ratings and keeps unrelated colons in the text", () => {
  expect(bankQuery("Codeforces: 1A difficulty:100", emptyBankSelection, taxonomy).params)
    .toMatchObject({search: "Codeforces: 1A", difficulty_min: 100, difficulty_max: 100});
});

it("rejects unknown tags, contradictions and invalid rating ranges", () => {
  for (const q of ["tag:", "tag:x", "tag:dp -tag:дп", "difficulty:0", "difficulty:1050", "difficulty:1800..1400", "difficulty:3600", "difficulty:100 difficulty:200"]) {
    expect(bankQuery(q, emptyBankSelection, taxonomy).error).toBeTruthy();
  }
});

it("completes tag aliases in place, preserving the rest of the query", () => {
  expect(bankSuggestions("two words -tag:дп", taxonomy)[0].label).toBe("two words -tag:dynamic-programming ");
});

it("offers only valid upper bounds and refuses to silently override form filters", () => {
  const values = bankSuggestions("tag:graphs difficulty:1800..1", taxonomy).map((s) => s.value);
  expect(values).toEqual(["difficulty:1800..1800", "difficulty:1800..1900"]);
  expect(bankQuery("difficulty:1500", {...emptyBankSelection, difficulty_min: 1000}, taxonomy).error).toBeTruthy();
});

it("keeps quoted tag names out of the semantic query", () => {
  const {params, error} = bankQuery('мосты -tag:"Динамическое программирование" в городе',
    {...emptyBankSelection, semantic: true}, taxonomy);
  expect(error).toBeUndefined();
  expect(bankQuery('tag:"dynamic programming"', emptyBankSelection, taxonomy).params.tags).toEqual(["dynamic-programming"]);
  expect(params).toMatchObject({semantic: true, exclude_tags: ["dynamic-programming"], search: "мосты в городе"});
});

it("validates rating bounds entered in the form too", () => {
  expect(bankQuery("", {...emptyBankSelection, difficulty_min: 1050}, taxonomy).error).toBeTruthy();
  expect(bankQuery("", {...emptyBankSelection, difficulty_min: 2000, difficulty_max: 1000}, taxonomy).error).toBeTruthy();
});
