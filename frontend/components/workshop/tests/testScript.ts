import type {ProblemDraft, ProblemDraftTest} from "@/contracts/core/v1/schema";

type ScriptStep = {
  generator: string;
  args: string[];
};

export type ParsedScriptTest = {
  line: number;
  steps: ScriptStep[];
  file: string;
};

type ScriptError = {
  line: number;
  message: string;
};

type ScriptParseResult = {
  tests: ParsedScriptTest[];
  errors: ScriptError[];
};

const MAX_RANGE_EXPANSION = 500;

const expandTokens = (tokens: string[]): {variants: string[][]; error?: string} => {
  // Expand {start..end} range tokens, e.g. gen 1000 {1..15} -> 15 commands.
  let variants: string[][] = [[]];
  for (const token of tokens) {
    const match = /^(.*)\{(-?\d+)\.\.(-?\d+)\}(.*)$/.exec(token);
    if (!match) {
      for (const v of variants) {
        v.push(token);
      }
      continue;
    }
    const prefix = match[1] ?? "";
    const start = Number(match[2]);
    const end = Number(match[3]);
    const suffix = match[4] ?? "";
    const step = start <= end ? 1 : -1;
    const count = Math.abs(end - start) + 1;
    if (variants.length * count > MAX_RANGE_EXPANSION) {
      return {variants: [], error: `Слишком много тестов в одной строке (лимит ${MAX_RANGE_EXPANSION})`};
    }
    const next: string[][] = [];
    for (const base of variants) {
      for (let i = 0; i < count; i++) {
        next.push([...base, `${prefix}${start + i * step}${suffix}`]);
      }
    }
    variants = next;
  }
  return {variants};
};

// Parse Polygon-style generator script lines:
//   gen_rand 1000 {1..15}
//   gen_tree 50 | shuffle 42 > test.in
export const parseTestScript = (source: string, knownGenerators: ReadonlySet<string>): ScriptParseResult => {
  const tests: ParsedScriptTest[] = [];
  const errors: ScriptError[] = [];
  const lines = source.split(/\r?\n/);

  for (let idx = 0; idx < lines.length; idx++) {
    const lineNo = idx + 1;
    const raw = lines[idx]?.trim() ?? "";
    if (!raw || raw.startsWith("#")) {
      continue;
    }

    let commandPart = raw;
    let file = "";
    const redirectIdx = raw.indexOf(">");
    if (redirectIdx !== -1) {
      commandPart = raw.slice(0, redirectIdx).trim();
      file = raw.slice(redirectIdx + 1).trim();
      if (!file) {
        errors.push({line: lineNo, message: "Укажите имя файла после «>»"});
        continue;
      }
    }

    const rawSteps = commandPart.split("|").map((s) => s.trim());
    if (rawSteps.some((s) => s === "")) {
      errors.push({line: lineNo, message: "Пустой шаг в конвейере «|»"});
      continue;
    }

    // Expand ranges across the whole line per step.
    type StepVariants = ScriptStep[];
    let combined: StepVariants[] = [[]];
    let failed = false;

    for (const rawStep of rawSteps) {
      const tokens = rawStep.split(/\s+/).filter(Boolean);
      const generator = tokens[0] ?? "";
      if (!generator) {
        errors.push({line: lineNo, message: "Не указан генератор"});
        failed = true;
        break;
      }
      if (knownGenerators.size > 0 && !knownGenerators.has(generator)) {
        errors.push({line: lineNo, message: `Неизвестный генератор «${generator}»`});
        failed = true;
        break;
      }
      const {variants, error} = expandTokens(tokens.slice(1));
      if (error) {
        errors.push({line: lineNo, message: error});
        failed = true;
        break;
      }
      if (combined.length * variants.length > MAX_RANGE_EXPANSION) {
        errors.push({line: lineNo, message: `Слишком много тестов в строке (лимит ${MAX_RANGE_EXPANSION})`});
        failed = true;
        break;
      }
      const next: StepVariants[] = [];
      for (const prefix of combined) {
        for (const args of variants) {
          next.push([...prefix, {generator, args}]);
        }
      }
      combined = next;
    }

    if (failed) {
      continue;
    }

    for (const steps of combined) {
      tests.push({line: lineNo, steps, file});
    }
  }

  return {tests, errors};
};

export const applyTestScript = (
  draft: ProblemDraft,
  groupId: string,
  parsed: ParsedScriptTest[],
  options: {points: number; replaceGeneratedInGroup: boolean; interactive: boolean},
): ProblemDraft => {
  const kept = options.replaceGeneratedInGroup
    ? draft.tests.filter((t) => !(t.group_id === groupId && t.input.mode === "generator"))
    : draft.tests;

  const added: ProblemDraftTest[] = parsed.map((item) => ({
    id: crypto.randomUUID(),
    ordinal: 0,
    group_id: groupId,
    points: options.points,
    sample: false,
    pretest: false,
    statement_input: null,
    statement_output: null,
    input: {
      mode: "generator",
      object_id: null,
      steps: item.steps,
      file: item.file,
    },
    answer: {
      mode: options.interactive ? "interactive" : "generated",
      object_id: null,
      solution: null,
    },
  }));

  const tests = [...kept, ...added].map((t, i) => ({...t, ordinal: i + 1}));
  return {...draft, tests};
};
