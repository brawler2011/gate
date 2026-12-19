import {Badge, Box, Code, Group, Loader, Paper, ScrollArea, Select, Stack, Table, Text, Tooltip} from "@mantine/core";
import {useMemo, useState, type ReactNode} from "react";

import {DraftGate} from "./draft/DraftGate";
import {formatPoints} from "./draft/draftOps";
import {useBuildReport, useProblemBuilds} from "./useProblemBuilds";

import type {ProblemBuildSolution, ProblemBuildSolutionTest, ProblemDraft} from "@/contracts/core/v1/schema";

type Props = {
  problemId: string;
};

const VERDICT_COLOR: Record<string, string> = {
  OK: "green",
  POINTS: "blue",
  TLE: "orange",
  ILE: "orange",
  MLE: "grape",
  OLE: "grape",
  WA: "red",
  PE: "red",
  RE: "red",
  CE: "red",
  FAIL: "red",
};

const verdictColor = (verdict: string): string => VERDICT_COLOR[verdict] ?? "gray";

type SelectedCell = {
  solution: string;
  cell: ProblemBuildSolutionTest;
};

const InvocationsView = ({draft, problemId}: {draft: ProblemDraft; problemId: string}): ReactNode => {
  const builds = useProblemBuilds(problemId);
  const candidateBuilds = useMemo(
    () => (builds.data ?? []).filter((b) => b.has_solutions || b.state === "running" || b.state === "queued"),
    [builds.data],
  );
  const [chosenBuildId, setChosenBuildId] = useState<string | null>(null);
  const activeBuildId = chosenBuildId ?? candidateBuilds[0]?.id ?? builds.data?.[0]?.id;
  const report = useBuildReport(problemId, activeBuildId);
  const [selected, setSelected] = useState<SelectedCell | null>(null);

  const solutions: ProblemBuildSolution[] = useMemo(() => report.data?.solutions ?? [], [report.data]);
  const testOrdinals = useMemo(() => {
    const set = new Set<number>();
    for (const sol of solutions) {
      for (const t of sol.tests ?? []) {
        set.add(t.test);
      }
    }
    return Array.from(set).sort((a, b) => a - b);
  }, [solutions]);

  const expectedByName = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const s of draft.solutions) {
      map.set(s.name, s.verdicts);
    }
    return map;
  }, [draft.solutions]);

  if (builds.isPending) {
    return <Loader size="sm" />;
  }
  if (!builds.data || builds.data.length === 0) {
    return (
      <Text size="sm" c="dimmed">
        Сборок ещё не было. Нажмите «Собрать» в верхней панели.
      </Text>
    );
  }

  const stateColor = (state: string): string => {
    if (state === "succeeded") {
      return "green";
    }
    if (state === "failed") {
      return "red";
    }
    return "blue";
  };

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center" wrap="wrap">
        <Group gap="sm">
          <Select
            size="xs"
            w={260}
            data={builds.data.map((b) => ({
              value: b.id,
              label: `${new Date(b.created_at).toLocaleString("ru-RU", {day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit"})} · ${b.state}`,
            }))}
            value={activeBuildId ?? null}
            allowDeselect={false}
            onChange={(value) => {
              setChosenBuildId(value);
              setSelected(null);
            }}
          />
          {report.isFetching && <Loader size="xs" />}
        </Group>
        {report.data && (
          <Group gap="xs">
            <Badge size="sm" variant="light" color={stateColor(report.data.state)}>
              {report.data.state}
            </Badge>
            <Badge size="sm" variant="light" color="gray">
              Решений: {solutions.length}
            </Badge>
            <Badge size="sm" variant="light" color="gray">
              Тестов: {testOrdinals.length || draft.tests.length}
            </Badge>
          </Group>
        )}
      </Group>

      {report.error && (
        <Text size="sm" c="red">
          {report.error.message}
        </Text>
      )}

      {solutions.length === 0 && !report.isPending ? (
        <Text size="sm" c="dimmed">
          В выбранной сборке нет результатов прогона решений.
        </Text>
      ) : (
        <>
          <Table withTableBorder highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Решение</Table.Th>
                <Table.Th>Ожидание</Table.Th>
                <Table.Th>Вердикт</Table.Th>
                <Table.Th>Макс. время</Table.Th>
                {draft.grading === "points" && <Table.Th>Баллы</Table.Th>}
                <Table.Th>Статус</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {solutions.map((sol) => {
                const expected = expectedByName.get(sol.name) ?? [];
                return (
                  <Table.Tr key={sol.name}>
                    <Table.Td ff="monospace" fw={draft.main_solution === sol.name ? 600 : 400}>
                      {draft.main_solution === sol.name ? "★ " : ""}
                      {sol.name}
                    </Table.Td>
                    <Table.Td ff="monospace" fz="xs" c="dimmed">
                      {expected.length > 0 ? expected.join(" | ") : "—"}
                    </Table.Td>
                    <Table.Td>
                      <Group gap={6} wrap="nowrap">
                        <Badge size="xs" variant="light" color={verdictColor(sol.verdict)} ff="monospace">
                          {sol.verdict}
                        </Badge>
                        {sol.test !== null && sol.test !== undefined && (
                          <Text size="xs" c="dimmed" ff="monospace">
                            #{sol.test}
                          </Text>
                        )}
                      </Group>
                    </Table.Td>
                    <Table.Td ff="monospace" fz="xs">
                      {sol.time_ms} ms
                    </Table.Td>
                    {draft.grading === "points" && (
                      <Table.Td ff="monospace" fz="xs">
                        {sol.points !== null && sol.points !== undefined ? formatPoints(sol.points) : "—"}
                      </Table.Td>
                    )}
                    <Table.Td>
                      {sol.mismatch ? (
                        <Text size="xs" c="red">
                          {sol.mismatch}
                        </Text>
                      ) : (
                        <Badge size="xs" variant="light" color="green">
                          OK
                        </Badge>
                      )}
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>

          {testOrdinals.length > 0 && (
            <Stack gap="xs">
              <Text size="xs" fw={600} c="dimmed" tt="uppercase">
                Матрица тестов
              </Text>
              <ScrollArea type="auto">
                <Table withTableBorder withColumnBorders fz="xs">
                  <Table.Thead>
                    <Table.Tr>
                      <Table.Th miw={140}>Решение</Table.Th>
                      {testOrdinals.map((ord) => (
                        <Table.Th key={ord} ta="center" px={6} ff="monospace">
                          {ord}
                        </Table.Th>
                      ))}
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {solutions.map((sol) => {
                      const byTest = new Map((sol.tests ?? []).map((t) => [t.test, t]));
                      return (
                        <Table.Tr key={sol.name}>
                          <Table.Td ff="monospace" fw={draft.main_solution === sol.name ? 600 : 400}>
                            {sol.name}
                          </Table.Td>
                          {testOrdinals.map((ord) => {
                            const cell = byTest.get(ord);
                            if (!cell) {
                              return (
                                <Table.Td key={ord} ta="center" px={4} c="dimmed">
                                  —
                                </Table.Td>
                              );
                            }
                            const isSel = selected?.solution === sol.name && selected.cell.test === ord;
                            return (
                              <Table.Td
                                key={ord}
                                ta="center"
                                px={4}
                                style={{
                                  cursor: "pointer",
                                  backgroundColor: isSel ? "var(--gate-bg-active)" : undefined,
                                }}
                                onClick={() => setSelected({solution: sol.name, cell})}
                              >
                                <Tooltip label={`${sol.name} #${ord}: ${cell.verdict} · ${cell.time_ms} ms${cell.message ? ` · ${cell.message}` : ""}`}>
                                  <Box>
                                    <Badge size="xs" variant="light" color={verdictColor(cell.verdict)} ff="monospace" px={5}>
                                      {cell.verdict}
                                    </Badge>
                                    <Text fz={10} c="dimmed" ff="monospace" lh={1.2} mt={2}>
                                      {cell.time_ms}ms
                                    </Text>
                                  </Box>
                                </Tooltip>
                              </Table.Td>
                            );
                          })}
                        </Table.Tr>
                      );
                    })}
                  </Table.Tbody>
                </Table>
              </ScrollArea>

              {selected && (
                <Paper withBorder p="sm">
                  <Group justify="space-between" mb={selected.cell.message ? "xs" : 0}>
                    <Group gap="xs">
                      <Text ff="monospace" size="sm" fw={600}>
                        {selected.solution} · тест #{selected.cell.test}
                      </Text>
                      <Badge size="xs" variant="light" color={verdictColor(selected.cell.verdict)} ff="monospace">
                        {selected.cell.verdict}
                      </Badge>
                    </Group>
                    <Group gap="md">
                      <Text size="xs" ff="monospace" c="dimmed">
                        {selected.cell.time_ms} ms
                      </Text>
                      {selected.cell.memory_kb !== null && selected.cell.memory_kb !== undefined && (
                        <Text size="xs" ff="monospace" c="dimmed">
                          {selected.cell.memory_kb} KB
                        </Text>
                      )}
                      {selected.cell.points !== null && selected.cell.points !== undefined && (
                        <Text size="xs" ff="monospace" c="dimmed">
                          {formatPoints(selected.cell.points)} б.
                        </Text>
                      )}
                    </Group>
                  </Group>
                  {selected.cell.message && (
                    <Code block style={{whiteSpace: "pre-wrap"}}>
                      {selected.cell.message}
                    </Code>
                  )}
                </Paper>
              )}
            </Stack>
          )}
        </>
      )}
    </Stack>
  );
};

export const WorkshopInvocationsTab = ({problemId}: Props): ReactNode => (
  <DraftGate problemId={problemId}>{(draft) => <InvocationsView draft={draft} problemId={problemId} />}</DraftGate>
);
