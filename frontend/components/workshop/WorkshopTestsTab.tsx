import {
  ActionIcon,
  Anchor,
  Badge,
  Button,
  Checkbox,
  Code,
  Grid,
  Group,
  Loader,
  MultiSelect,
  NumberInput,
  Paper,
  Select,
  Stack,
  Switch,
  Table,
  Tabs,
  Text,
  TextInput,
  Tooltip,
} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconArrowDown, IconArrowUp, IconEye, IconPencil, IconPlus, IconRefresh, IconTrash, IconX} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useMemo, useState, type ReactNode} from "react";

import {CodeEditor} from "@/components/shared/CodeEditor";
import {SaveActions} from "@/components/shared/SaveActions";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {useWorkshopDirty} from "@/components/workshop/WorkshopContext";

import {DraftGate} from "./draft/DraftGate";
import {
  addGroup,
  formatPoints,
  groupLabel,
  groupMaxPoints,
  groupRows,
  isInteractive,
  moveTest,
  newGeneratedTest,
  newManualTest,
  regenerateTests,
  removeGroup,
  removeTest,
  requirableGroups,
  setGroupTestPoints,
  sumPoints,
  updateGroup,
  upsertTest,
} from "./draft/draftOps";
import {objectUrl, useSaveDraft, useUploadToDraft} from "./draft/useDraft";
import {TestEditorModal, type TestFiles} from "./tests/TestEditorModal";
import {applyTestScript, parseTestScript} from "./tests/testScript";

import type {ProblemDraft, ProblemDraftGroup, ProblemDraftTest} from "@/contracts/core/v1/schema";

type PanelProps = {
  draft: ProblemDraft;
  problemId: string;
};

const AGGREGATES = [
  {value: "min", label: "Всё или ничего"},
  {value: "sum", label: "Сумма"},
  {value: "max", label: "Максимум"},
  {value: "avg", label: "Среднее"},
];

const FEEDBACK = [
  {value: "complete", label: "Все тесты"},
  {value: "icpc", label: "До первой ошибки"},
  {value: "points", label: "Только баллы"},
  {value: "none", label: "Ничего"},
];

const parseArgs = (text: string): string[] => text.split(/\s+/).filter((part) => part !== "");

const ArgsInput = ({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string[];
  onChange: (args: string[]) => void;
}): ReactNode => (
  <TextInput
    size="xs"
    label={label}
    value={value.join(" ")}
    onChange={(e) => onChange(parseArgs(e.currentTarget.value))}
  />
);

const ObjectPreview = ({
  problemId,
  objectId,
  title,
}: {
  problemId: string;
  objectId: string | null;
  title: string;
}): ReactNode => {
  const query = useQuery({
    queryKey: ["draft-object-preview", problemId, objectId],
    enabled: Boolean(objectId),
    staleTime: Infinity,
    queryFn: async ({signal}) => {
      const res = await fetch(objectUrl(problemId, objectId!), {signal});
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const text = await res.text();
      return text.length > 8192 ? `${text.slice(0, 8192)}\n…` : text;
    },
  });

  const renderContent = (): ReactNode => {
    if (!objectId) {
      return (
        <Text size="xs" c="dimmed">
          —
        </Text>
      );
    }
    if (query.isPending) {
      return <Loader size="xs" />;
    }
    if (query.error) {
      return (
        <Text size="xs" c="red">
          {query.error.message}
        </Text>
      );
    }
    return (
      <Code block style={{maxHeight: 220, overflow: "auto", whiteSpace: "pre"}}>
        {query.data || "(пусто)"}
      </Code>
    );
  };

  return (
    <Stack gap={4}>
      <Group justify="space-between">
        <Text size="xs" fw={600} c="dimmed">
          {title}
        </Text>
        {objectId && (
          <Anchor size="xs" href={objectUrl(problemId, objectId)} target="_blank" rel="noreferrer">
            открыть
          </Anchor>
        )}
      </Group>
      {renderContent()}
    </Stack>
  );
};

type GroupPatch = Parameters<typeof updateGroup>[2];

const GroupsSection = ({draft, problemId}: PanelProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const [name, setName] = useState("");
  const [parent, setParent] = useState<string | null>(null);
  const [patches, setPatches] = useState<Record<string, GroupPatch>>({});
  const [groupPoints, setGroupPoints] = useState<Record<string, number>>({});
  const rows = groupRows(draft);
  const maxPoints = groupMaxPoints(draft);
  const adaptedChecker = [draft.checker, draft.interactor].some((p) => p?.adapter);
  const adaptedValidators = draft.validators.some((v) => v.adapter);

  const dirty = Object.keys(patches).length > 0 || Object.keys(groupPoints).length > 0;
  useWorkshopDirty("groups", dirty);

  const stage = (id: string, patch: GroupPatch) =>
    setPatches((prev) => ({...prev, [id]: {...prev[id], ...patch}}));

  const effective = (group: ProblemDraftGroup): ProblemDraftGroup => ({
    ...group,
    ...patches[group.id],
  });

  const handleSave = async () => {
    const ok = await save((current) => {
      let next = current;
      for (const [id, patch] of Object.entries(patches)) {
        next = updateGroup(next, id, patch);
      }
      for (const [id, pts] of Object.entries(groupPoints)) {
        next = setGroupTestPoints(next, id, pts);
      }
      return next;
    });
    if (ok) {
      setPatches({});
      setGroupPoints({});
      notifications.show({title: "Сохранено", message: "Группы обновлены", color: "green"});
    }
  };

  const isPoints = draft.grading === "points";

  return (
    <SectionPaper
      title="Группы тестов"
      actions={
        <SaveActions
          dirty={dirty}
          saving={isSaving}
          onSave={() => void handleSave()}
          onReset={() => {
            setPatches({});
            setGroupPoints({});
          }}
        />
      }
    >
      <Stack gap="sm">
        <Table withTableBorder>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Группа</Table.Th>
              {isPoints && <Table.Th>Начисление</Table.Th>}
              <Table.Th>Стоп</Table.Th>
              <Table.Th>Фидбек</Table.Th>
              <Table.Th>Требует</Table.Th>
              {(adaptedChecker || adaptedValidators) && <Table.Th>Аргументы</Table.Th>}
              {isPoints && <Table.Th>Баллы</Table.Th>}
              <Table.Th w={40} />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map(({group: rawGroup, depth}) => {
              const group = effective(rawGroup);
              return (
                <Table.Tr key={group.id}>
                  <Table.Td pl={8 + depth * 18}>
                    {depth === 0 ? (
                      <Text size="sm" c="dimmed">
                        {groupLabel(group)}
                      </Text>
                    ) : (
                      <TextInput
                        size="xs"
                        value={group.name}
                        onChange={(e) => stage(group.id, {name: e.currentTarget.value})}
                      />
                    )}
                  </Table.Td>
                  {isPoints && (
                    <Table.Td>
                      <Select
                        size="xs"
                        data={AGGREGATES}
                        value={group.aggregate}
                        allowDeselect={false}
                        onChange={(value) => value && stage(group.id, {aggregate: value as ProblemDraftGroup["aggregate"]})}
                      />
                    </Table.Td>
                  )}
                  <Table.Td>
                    <Checkbox
                      aria-label="До первой ошибки"
                      checked={group.stop_on_failure}
                      onChange={(e) => stage(group.id, {stop_on_failure: e.currentTarget.checked})}
                    />
                  </Table.Td>
                  <Table.Td>
                    <Select
                      size="xs"
                      data={FEEDBACK}
                      value={group.feedback}
                      allowDeselect={false}
                      onChange={(value) => value && stage(group.id, {feedback: value as ProblemDraftGroup["feedback"]})}
                    />
                  </Table.Td>
                  <Table.Td>
                    {depth > 0 && (
                      <MultiSelect
                        size="xs"
                        data={requirableGroups(draft, group.id).map((g) => ({value: g.id, label: groupLabel(g)}))}
                        value={group.requires}
                        placeholder="—"
                        onChange={(ids) => stage(group.id, {requires: ids})}
                      />
                    )}
                  </Table.Td>
                  {(adaptedChecker || adaptedValidators) && (
                    <Table.Td>
                      <Stack gap={4}>
                        {adaptedChecker && (
                          <ArgsInput label="чекер" value={group.checker_args} onChange={(args) => stage(group.id, {checker_args: args})} />
                        )}
                        {adaptedValidators && (
                          <ArgsInput label="валидаторы" value={group.validator_args} onChange={(args) => stage(group.id, {validator_args: args})} />
                        )}
                      </Stack>
                    </Table.Td>
                  )}
                  {isPoints && (
                    <Table.Td>
                      <Group gap="xs" wrap="nowrap">
                        <Text size="sm" ff="monospace">
                          {formatPoints(maxPoints.get(group.id) ?? 0)}
                        </Text>
                        <NumberInput
                          size="xs"
                          w={86}
                          placeholder="вес…"
                          value={groupPoints[group.id] ?? ""}
                          min={0}
                          decimalScale={2}
                          hideControls
                          onChange={(value) => {
                            if (typeof value === "number" && Number.isFinite(value) && value >= 0) {
                              setGroupPoints((prev) => ({...prev, [group.id]: Math.round(value * 100) / 100}));
                            } else {
                              setGroupPoints((prev) => {
                                const next = {...prev};
                                delete next[group.id];
                                return next;
                              });
                            }
                          }}
                        />
                      </Group>
                    </Table.Td>
                  )}
                  <Table.Td>
                    {depth > 0 && (
                      <ActionIcon variant="subtle" color="red" onClick={() => void save((current) => removeGroup(current, group.id))}>
                        <IconTrash size={15} />
                      </ActionIcon>
                    )}
                  </Table.Td>
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
        <Group align="flex-end" gap="xs">
          <TextInput size="xs" label="Новая группа" placeholder="subtask1" value={name} onChange={(e) => setName(e.currentTarget.value)} />
          <Select
            size="xs"
            label="Родитель"
            data={rows.map(({group, depth}) => ({value: group.id, label: "\u2003".repeat(depth) + groupLabel(group)}))}
            value={parent ?? draft.testset.id}
            allowDeselect={false}
            onChange={setParent}
          />
          <Button
            size="xs"
            variant="light"
            leftSection={<IconPlus size={14} />}
            disabled={name.trim() === ""}
            loading={isSaving}
            onClick={async () => {
              if (await save((current) => addGroup(current, parent ?? current.testset.id, name.trim()))) {
                setName("");
              }
            }}
          >
            Добавить
          </Button>
        </Group>
      </Stack>
    </SectionPaper>
  );
};

const ScriptSection = ({draft, problemId}: PanelProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const rows = groupRows(draft);
  const [groupId, setGroupId] = useState<string>(rows.at(-1)?.group.id ?? draft.testset.id);
  const [points, setPoints] = useState<number>(draft.grading === "points" ? 1 : 0);
  const [replaceInGroup, setReplaceInGroup] = useState(false);
  const [script, setScript] = useState<string>(() => {
    const firstGen = draft.generators[0]?.name;
    return firstGen ? `${firstGen} {1..5}` : "";
  });

  const knownGenerators = useMemo(() => new Set(draft.generators.map((g) => g.name)), [draft.generators]);
  const parsed = useMemo(() => parseTestScript(script, knownGenerators), [script, knownGenerators]);

  const handleApply = async () => {
    if (parsed.errors.length > 0 || parsed.tests.length === 0) {
      return;
    }
    const ok = await save((current) =>
      applyTestScript(current, groupId, parsed.tests, {
        points,
        replaceGeneratedInGroup: replaceInGroup,
        interactive: isInteractive(current.type),
      }),
    );
    if (ok) {
      notifications.show({
        title: "Тесты добавлены",
        message: `${parsed.tests.length} шт.`,
        color: "green",
      });
    }
  };

  return (
    <Grid gutter="md">
      <Grid.Col span={{base: 12, lg: 7}}>
        <Stack gap="xs">
          <Group gap="xs" align="flex-end" wrap="wrap">
            <Select
              size="xs"
              label="Группа"
              w={180}
              data={rows.map(({group, depth}) => ({value: group.id, label: "\u2003".repeat(depth) + groupLabel(group)}))}
              value={groupId}
              allowDeselect={false}
              onChange={(v) => v && setGroupId(v)}
            />
            {draft.grading === "points" && (
              <NumberInput
                size="xs"
                label="Вес теста"
                w={96}
                value={points}
                min={0}
                decimalScale={2}
                hideControls
                onChange={(v) => setPoints(typeof v === "number" ? v : 0)}
              />
            )}
            <Switch
              size="xs"
              label="Заменить сгенерированные в группе"
              checked={replaceInGroup}
              onChange={(e) => setReplaceInGroup(e.currentTarget.checked)}
              mb={6}
            />
            <Button
              size="xs"
              ml="auto"
              loading={isSaving}
              disabled={parsed.errors.length > 0 || parsed.tests.length === 0}
              onClick={() => void handleApply()}
            >
              Применить ({parsed.tests.length})
            </Button>
          </Group>

          <CodeEditor
            value={script}
            onChange={setScript}
            minHeight={280}
            maxHeight={520}
            placeholder="gen_rand 1000 {1..15}"
            onSave={() => void handleApply()}
          />

          {draft.generators.length > 0 && (
            <Group gap={6}>
              {draft.generators.map((g) => (
                <Badge key={g.name} size="xs" variant="light" color="gray" ff="monospace">
                  {g.name}
                </Badge>
              ))}
            </Group>
          )}
        </Stack>
      </Grid.Col>

      <Grid.Col span={{base: 12, lg: 5}}>
        <Paper withBorder p="sm">
          <Stack gap="xs">
            <Group justify="space-between">
              <Text size="xs" fw={600} c="dimmed">
                План ({parsed.tests.length})
              </Text>
              {parsed.errors.length > 0 && (
                <Badge size="xs" variant="light" color="red">
                  Ошибок: {parsed.errors.length}
                </Badge>
              )}
            </Group>

            {parsed.errors.length > 0 && (
              <Stack gap={4}>
                {parsed.errors.map((err, i) => (
                  <Text key={i} size="xs" c="red" ff="monospace">
                    L{err.line}: {err.message}
                  </Text>
                ))}
              </Stack>
            )}

            {parsed.tests.length > 0 && (
              <Table withTableBorder fz="xs">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th w={44}>#</Table.Th>
                    <Table.Th>Команда</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {parsed.tests.slice(0, 30).map((t, i) => (
                    <Table.Tr key={i}>
                      <Table.Td ff="monospace" c="dimmed">
                        {i + 1}
                      </Table.Td>
                      <Table.Td ff="monospace">
                        {t.steps.map((s) => [s.generator, ...s.args].join(" ")).join(" | ")}
                        {t.file ? ` > ${t.file}` : ""}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                  {parsed.tests.length > 30 && (
                    <Table.Tr>
                      <Table.Td colSpan={2} c="dimmed">
                        … ещё {parsed.tests.length - 30}
                      </Table.Td>
                    </Table.Tr>
                  )}
                </Table.Tbody>
              </Table>
            )}
          </Stack>
        </Paper>
      </Grid.Col>
    </Grid>
  );
};

const describeInput = (test: ProblemDraftTest, problemId: string): ReactNode => {
  if (test.input.mode === "manual") {
    return test.input.object_id ? (
      <Anchor size="xs" href={objectUrl(problemId, test.input.object_id)} target="_blank" rel="noreferrer">
        файл
      </Anchor>
    ) : (
      <Badge size="xs" color="orange" variant="light">
        нет файла
      </Badge>
    );
  }
  const command = test.input.steps.map((step) => [step.generator || "?", ...step.args].join(" ")).join(" | ");
  return (
    <Group gap={6} wrap="nowrap">
      <Text size="xs" ff="monospace">
        {command}
        {test.input.file && ` → ${test.input.file}`}
      </Text>
      {test.input.object_id && (
        <Badge size="xs" variant="light" color="green">
          кэш
        </Badge>
      )}
    </Group>
  );
};

const describeAnswer = (test: ProblemDraftTest, problemId: string): ReactNode => {
  if (test.answer.mode === "interactive") {
    return (
      <Text size="xs" c="dimmed">
        интерактор
      </Text>
    );
  }
  if (test.answer.mode === "generated") {
    return <Text size="xs">решение</Text>;
  }
  return test.answer.object_id ? (
    <Anchor size="xs" href={objectUrl(problemId, test.answer.object_id)} target="_blank" rel="noreferrer">
      файл
    </Anchor>
  ) : (
    <Badge size="xs" color="orange" variant="light">
      нет файла
    </Badge>
  );
};

const TestsListSection = ({draft, problemId}: PanelProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const {upload, isUploading} = useUploadToDraft(problemId);
  const [editing, setEditing] = useState<{test: ProblemDraftTest; isNew: boolean} | null>(null);
  const [previewId, setPreviewId] = useState<string | null>(null);
  const [groupFilter, setGroupFilter] = useState<string>("all");
  const [selected, setSelected] = useState<string[]>([]);
  const [pointEdits, setPointEdits] = useState<Record<string, number>>({});
  const hasPointEdits = Object.keys(pointEdits).length > 0;
  useWorkshopDirty("test-points", hasPointEdits);

  const savePointEdits = async () => {
    const ok = await save((current) => {
      let next = current;
      for (const [id, pts] of Object.entries(pointEdits)) {
        const test = next.tests.find((t) => t.id === id);
        if (test) {
          next = upsertTest(next, {...test, points: pts});
        }
      }
      return next;
    });
    if (ok) {
      setPointEdits({});
    }
  };

  const rows = groupRows(draft);
  const groupNames = new Map(rows.map(({group}) => [group.id, groupLabel(group)]));
  const visibleTests = groupFilter === "all" ? draft.tests : draft.tests.filter((t) => t.group_id === groupFilter);
  const generated = visibleTests.filter((test) => test.input.mode === "generator");
  const selectedCount = generated.filter((test) => selected.includes(test.id)).length;
  const previewTest = previewId ? draft.tests.find((t) => t.id === previewId) ?? null : null;

  const create = (kind: "manual" | "generator") => {
    const groupId = groupFilter !== "all" ? groupFilter : rows.at(-1)!.group.id;
    const test = kind === "manual" ? newManualTest(draft, groupId) : newGeneratedTest(draft, groupId);
    setEditing({test, isNew: true});
  };

  const submit = async (test: ProblemDraftTest, files: TestFiles) => {
    const ok =
      files.input || files.answer
        ? await upload({
          change: {test},
          files: {input: files.input ?? undefined, answer: files.answer ?? undefined},
        }).then(
          () => true,
          () => false,
        )
        : await save((current) => upsertTest(current, test));
    if (ok) {
      setEditing(null);
    }
  };

  return (
    <Stack gap="sm">
      <Group justify="space-between" wrap="wrap" gap="xs">
        <Group gap="xs">
          {rows.length > 1 && (
            <Select
              size="xs"
              w={170}
              value={groupFilter}
              allowDeselect={false}
              onChange={(v) => setGroupFilter(v ?? "all")}
              data={[
                {value: "all", label: `Все группы (${draft.tests.length})`},
                ...rows.map(({group}) => ({
                  value: group.id,
                  label: `${groupLabel(group)} (${draft.tests.filter((t) => t.group_id === group.id).length})`,
                })),
              ]}
            />
          )}
          {generated.length > 0 && (
            <Button
              size="xs"
              variant="subtle"
              leftSection={<IconRefresh size={13} />}
              disabled={isSaving}
              onClick={() => void save((current) => regenerateTests(current, selectedCount > 0 ? selected : undefined))}
            >
              {selectedCount > 0 ? `Перегенерировать (${selectedCount})` : "Перегенерировать все"}
            </Button>
          )}
        </Group>
        <Group gap="xs">
          {hasPointEdits && (
            <SaveActions
              dirty={hasPointEdits}
              saving={isSaving}
              onSave={() => void savePointEdits()}
              onReset={() => setPointEdits({})}
            />
          )}
          <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => create("manual")}>
            Из файлов
          </Button>
          <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => create("generator")}>
            Генератор
          </Button>
        </Group>
      </Group>

      <Grid gutter="md">
        <Grid.Col span={{base: 12, lg: previewTest ? 8 : 12}}>
          {visibleTests.length > 0 ? (
            <Table withTableBorder highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th w={32}>
                    <Checkbox
                      aria-label="Выбрать все сгенерированные тесты"
                      disabled={generated.length === 0}
                      checked={generated.length > 0 && selectedCount === generated.length}
                      indeterminate={selectedCount > 0 && selectedCount < generated.length}
                      onChange={(event) =>
                        setSelected(event.currentTarget.checked ? generated.map((test) => test.id) : [])
                      }
                    />
                  </Table.Th>
                  <Table.Th w={64}>№</Table.Th>
                  <Table.Th>Группа</Table.Th>
                  <Table.Th>Вход</Table.Th>
                  <Table.Th>Ответ</Table.Th>
                  {draft.grading === "points" && (
                    <Table.Th w={110}>Вес ({formatPoints(sumPoints(draft.tests))})</Table.Th>
                  )}
                  <Table.Th w={116} />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {visibleTests.map((test) => {
                  const index = draft.tests.findIndex((t) => t.id === test.id);
                  return (
                    <Table.Tr
                      key={test.id}
                      style={{backgroundColor: previewId === test.id ? "var(--gate-bg-active)" : undefined}}
                    >
                      <Table.Td>
                        <Checkbox
                          aria-label={`Выбрать тест ${test.ordinal}`}
                          disabled={test.input.mode !== "generator"}
                          checked={selected.includes(test.id)}
                          onChange={(event) =>
                            setSelected(
                              event.currentTarget.checked
                                ? [...selected, test.id]
                                : selected.filter((id) => id !== test.id),
                            )
                          }
                        />
                      </Table.Td>
                      <Table.Td ff="monospace">
                        {test.ordinal}
                        {test.sample && (
                          <Tooltip
                            label="Задайте ввод для условия"
                            disabled={!(isInteractive(draft.type) && test.statement_input === null)}
                          >
                            <Badge
                              ml={4}
                              size="xs"
                              variant="light"
                              color={isInteractive(draft.type) && test.statement_input === null ? "yellow" : "blue"}
                            >
                              S
                            </Badge>
                          </Tooltip>
                        )}
                        {test.pretest && (
                          <Badge ml={4} size="xs" variant="light" color="grape">
                            P
                          </Badge>
                        )}
                      </Table.Td>
                      <Table.Td fz="xs">{groupNames.get(test.group_id) ?? "?"}</Table.Td>
                      <Table.Td>{describeInput(test, problemId)}</Table.Td>
                      <Table.Td>{describeAnswer(test, problemId)}</Table.Td>
                      {draft.grading === "points" && (
                        <Table.Td>
                          <NumberInput
                            size="xs"
                            w={72}
                            value={pointEdits[test.id] ?? test.points}
                            min={0}
                            decimalScale={2}
                            hideControls
                            onChange={(value) => {
                              if (typeof value !== "number" || !Number.isFinite(value)) {
                                return;
                              }
                              const rounded = Math.round(value * 100) / 100;
                              setPointEdits((prev) => {
                                if (Math.round(rounded * 100) === Math.round(test.points * 100)) {
                                  const next = {...prev};
                                  delete next[test.id];
                                  return next;
                                }
                                return {...prev, [test.id]: rounded};
                              });
                            }}
                          />
                        </Table.Td>
                      )}
                      <Table.Td>
                        <Group gap={2} wrap="nowrap">
                          <ActionIcon
                            size="sm"
                            variant={previewId === test.id ? "light" : "subtle"}
                            onClick={() => setPreviewId(previewId === test.id ? null : test.id)}
                          >
                            <IconEye size={14} />
                          </ActionIcon>
                          <ActionIcon
                            size="sm"
                            variant="subtle"
                            disabled={index <= 0 || isSaving}
                            onClick={() => void save((current) => moveTest(current, test.id, -1))}
                          >
                            <IconArrowUp size={14} />
                          </ActionIcon>
                          <ActionIcon
                            size="sm"
                            variant="subtle"
                            disabled={index >= draft.tests.length - 1 || isSaving}
                            onClick={() => void save((current) => moveTest(current, test.id, 1))}
                          >
                            <IconArrowDown size={14} />
                          </ActionIcon>
                          <ActionIcon size="sm" variant="subtle" onClick={() => setEditing({test, isNew: false})}>
                            <IconPencil size={14} />
                          </ActionIcon>
                          <ActionIcon
                            size="sm"
                            variant="subtle"
                            color="red"
                            onClick={() => void save((current) => removeTest(current, test.id))}
                          >
                            <IconTrash size={14} />
                          </ActionIcon>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          ) : (
            <Text size="sm" c="dimmed">
              Тестов пока нет.
            </Text>
          )}
        </Grid.Col>

        {previewTest && (
          <Grid.Col span={{base: 12, lg: 4}}>
            <Paper withBorder p="sm">
              <Stack gap="sm">
                <Group justify="space-between">
                  <Text size="sm" fw={600} ff="monospace">
                    Тест #{previewTest.ordinal}
                  </Text>
                  <ActionIcon size="xs" variant="subtle" onClick={() => setPreviewId(null)}>
                    <IconX size={14} />
                  </ActionIcon>
                </Group>
                <ObjectPreview problemId={problemId} objectId={previewTest.input.object_id} title="Ввод" />
                <ObjectPreview problemId={problemId} objectId={previewTest.answer.object_id} title="Ответ" />
              </Stack>
            </Paper>
          </Grid.Col>
        )}
      </Grid>

      {editing && (
        <TestEditorModal
          key={editing.test.id}
          draft={draft}
          test={editing.test}
          isNew={editing.isNew}
          saving={isSaving || isUploading}
          onClose={() => setEditing(null)}
          onSubmit={(test, files) => void submit(test, files)}
        />
      )}
    </Stack>
  );
};

const TestsWorkspace = ({draft, problemId}: PanelProps): ReactNode => {
  const [mode, setMode] = useState<string>("tests");
  const groupsCount = groupRows(draft).length;

  return (
    <Tabs value={mode} onChange={(v) => v && setMode(v)}>
      <Tabs.List mb="md">
        <Tabs.Tab value="tests">Тесты ({draft.tests.length})</Tabs.Tab>
        <Tabs.Tab value="script">Скрипт</Tabs.Tab>
        <Tabs.Tab value="groups">Группы ({groupsCount})</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="tests">
        <TestsListSection draft={draft} problemId={problemId} />
      </Tabs.Panel>
      <Tabs.Panel value="script">
        <ScriptSection draft={draft} problemId={problemId} />
      </Tabs.Panel>
      <Tabs.Panel value="groups">
        <GroupsSection draft={draft} problemId={problemId} />
      </Tabs.Panel>
    </Tabs>
  );
};

export const WorkshopTestsTab = ({problemId}: {problemId: string}): ReactNode => (
  <DraftGate problemId={problemId}>{(draft) => <TestsWorkspace draft={draft} problemId={problemId} />}</DraftGate>
);
