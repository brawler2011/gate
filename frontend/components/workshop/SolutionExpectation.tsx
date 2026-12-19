import {Badge, Group, MultiSelect, NumberInput, Stack, Text} from "@mantine/core";
import {useState, type ReactNode} from "react";

import {SaveActions} from "@/components/shared/SaveActions";
import {useBuildReport, useProblemBuilds} from "@/components/workshop/useProblemBuilds";
import {useWorkshopDirty} from "@/components/workshop/WorkshopContext";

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

export const useLastSolutionResults = (problemId: string, enabled: boolean): ProblemBuildSolution[] | null => {
  const builds = useProblemBuilds(problemId, enabled);
  const summary = enabled ? builds.data?.find((item) => item.has_solutions) : undefined;
  const build = useBuildReport(problemId, summary?.id).data;
  return build?.solutions ?? null;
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
  saving?: boolean;
  onChange: (change: (current: ProblemDraft) => ProblemDraft) => void;
};

export const SolutionExpectation = ({draft, name, result, saving, onChange}: ExpectationProps): ReactNode => {
  const solution = draft.solutions.find((s) => s.name === name);
  const [verdicts, setVerdicts] = useState<ProblemSolutionVerdict[]>(solution?.verdicts ?? []);
  const [points, setPoints] = useState<number | string>(solution?.points ?? "");

  const nextPoints = typeof points === "number" ? points : null;
  const verdictsChanged =
    solution !== undefined &&
    (verdicts.length !== solution.verdicts.length || verdicts.some((v, i) => v !== solution.verdicts[i]));
  const pointsChanged = solution !== undefined && nextPoints !== solution.points;
  const dirty = verdictsChanged || pointsChanged;
  useWorkshopDirty(`expectation:${name}`, dirty);

  if (!solution) {
    return null;
  }

  return (
    <Stack gap={4}>
      <Group align="flex-end" wrap="wrap" gap="xs">
        <MultiSelect
          label="Ожидаемые вердикты"
          placeholder="Не запускать"
          data={VERDICTS}
          value={verdicts}
          onChange={(next) => setVerdicts(next as ProblemSolutionVerdict[])}
          clearable
          w={360}
        />
        {draft.grading === "points" && (
          <NumberInput
            label="Ожидаемые баллы"
            placeholder="Любые"
            value={points}
            min={0}
            decimalScale={2}
            onChange={setPoints}
            w={140}
          />
        )}
        {dirty && (
          <SaveActions
            dirty={dirty}
            saving={saving ?? false}
            onSave={() => onChange((current) => setSolutionExpectation(current, name, {verdicts, points: nextPoints}))}
            onReset={() => {
              setVerdicts(solution.verdicts);
              setPoints(solution.points ?? "");
            }}
          />
        )}
      </Group>
      {result && (
        <Text size="sm" c={result.mismatch ? "red" : "dimmed"}>
          Последняя сборка: {describeResult(result)}
          {result.mismatch && ` — не совпадает с ожидаемым (${result.mismatch})`}
        </Text>
      )}
    </Stack>
  );
};
