import {Badge, Group, MultiSelect, NumberInput, Stack, Text} from "@mantine/core";
import {useState, type ReactNode} from "react";

import {useBuildReport, useProblemBuilds} from "@/components/workshop/useProblemBuilds";

import {setSolutionExpectation} from "./draft/draftOps";

import type {ProblemBuildSolution, ProblemDraft, ProblemSolutionVerdict} from "@/contracts/core/v1/schema";

const VERDICTS: {value: ProblemSolutionVerdict; label: string}[] = [
  {value: "OK", label: "OK — принято"},
  {value: "WA", label: "WA — неправильный ответ"},
  {value: "PE", label: "PE — ошибка представления"},
  {value: "TLE", label: "TLE — превышено время"},
  {value: "ILE", label: "ILE — превышено время ожидания"},
  {value: "MLE", label: "MLE — превышена память"},
  {value: "OLE", label: "OLE — превышен вывод"},
  {value: "RE", label: "RE — ошибка выполнения"},
  {value: "FAIL", label: "FAIL — сбой чекера"},
  {value: "POINTS", label: "POINTS — частичные баллы"},
  {value: "CE", label: "CE — ошибка компиляции"},
];

// Results of the newest build that got as far as judging the solutions.
type SolutionResults = {revision: number; solutions: ProblemBuildSolution[]};

export const useLastSolutionResults = (problemId: string, enabled: boolean): SolutionResults | null => {
  const builds = useProblemBuilds(problemId, enabled);
  const summary = enabled ? builds.data?.find((item) => item.has_solutions) : undefined;
  const build = useBuildReport(problemId, summary?.id).data;
  return build?.solutions ? {revision: build.revision, solutions: build.solutions} : null;
};

export const ResultBadge = ({result}: {result: ProblemBuildSolution}): ReactNode => (
  <Badge size="xs" variant="light" color={result.mismatch ? "red" : "green"} title={result.mismatch || undefined}>
    {result.verdict}
  </Badge>
);

const describeResult = (result: ProblemBuildSolution): string =>
  [
    result.test === null ? result.verdict : `${result.verdict} на тесте ${result.test}`,
    result.verdict === "CE" ? null : `${result.time_ms} мс`,
    result.points === null ? null : `${result.points} баллов`,
  ]
    .filter(Boolean)
    .join(", ");

type ExpectationProps = {
  draft: ProblemDraft;
  name: string;
  result: ProblemBuildSolution | undefined;
  revision: number | undefined;
  onChange: (change: (current: ProblemDraft) => ProblemDraft) => void;
};

export const SolutionExpectation = ({draft, name, result, revision, onChange}: ExpectationProps): ReactNode => {
  const solution = draft.solutions.find((s) => s.name === name);
  // Saved on blur: saving every keystroke races drafts at the same revision.
  const [points, setPoints] = useState<number | string>(solution?.points ?? "");
  if (!solution) {
    return null;
  }
  return (
    <Stack gap={4}>
      <Group align="flex-end" wrap="wrap">
        <MultiSelect
          label="Ожидаемые вердикты"
          description="На каждом тесте OK или один из них; пусто — не запускать при сборке"
          data={VERDICTS}
          value={solution.verdicts}
          onChange={(verdicts) =>
            onChange((current) =>
              setSolutionExpectation(current, name, {verdicts: verdicts as ProblemSolutionVerdict[]}),
            )
          }
          clearable
          w={420}
        />
        {draft.grading === "points" && (
          <NumberInput
            label="Ожидаемые баллы"
            description="Пусто — любые"
            value={points}
            min={0}
            decimalScale={2}
            onChange={setPoints}
            onBlur={() => {
              const next = typeof points === "number" ? points : null;
              if (next !== solution.points) {
                onChange((current) => setSolutionExpectation(current, name, {points: next}));
              }
            }}
            w={160}
          />
        )}
      </Group>
      {result && (
        <Text size="sm" c={result.mismatch ? "red" : "dimmed"}>
          Сборка ревизии {revision}: {describeResult(result)}
          {result.mismatch && ` — не совпадает с ожидаемым (${result.mismatch})`}
        </Text>
      )}
    </Stack>
  );
};
