"use client";

import {Box, Button, Divider, Grid, Group, NumberInput, Select, Stack, Switch, Text, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useQuery, useQueryClient} from "@tanstack/react-query";
import {useState, useTransition} from "react";
import {useNavigate} from "react-router-dom";

import {SaveActions} from "@/components/shared/SaveActions";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {DraftGate} from "./draft/DraftGate";
import {formatPoints, isInteractive} from "./draft/draftOps";
import {useSaveDraft} from "./draft/useDraft";

import type {ProblemDraft} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

const PROBLEM_TYPE_OPTIONS = [
  {value: "standard", label: "Стандартная"},
  {value: "interactive", label: "Интерактивная"},
  {value: "communication", label: "Коммуникационная"},
  {value: "output-only", label: "Только вывод"},
];

const GRADING_OPTIONS = [
  {value: "pass-fail", label: "Всё или ничего"},
  {value: "points", label: "Баллы за тесты"},
];

type Props = {
  problemId: string;
};

type DraftFormProps = {draft: ProblemDraft; problemId: string; onReset: () => void};

const DraftForm = ({draft, problemId, onReset}: DraftFormProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const [title, setTitle] = useState(draft.title);
  const [shortName, setShortName] = useState(draft.short_name);
  const [type, setType] = useState<ProblemDraft["type"]>(draft.type);
  const [grading, setGrading] = useState<ProblemDraft["grading"]>(draft.grading);
  const [timeLimit, setTimeLimit] = useState<number | null>(draft.time_limit_ms);
  const [lastTimeLimit, setLastTimeLimit] = useState(draft.time_limit_ms ?? 1000);
  const rule = draft.time_rule;
  const [memoryLimit, setMemoryLimit] = useState<number>(draft.memory_limit_mb);
  const [mainSolution, setMainSolution] = useState(draft.main_solution);
  const [inputFile, setInputFile] = useState(draft.input_file);
  const [outputFile, setOutputFile] = useState(draft.output_file);
  const [eitherStreams, setEitherStreams] = useState(draft.either_streams);
  const namesFile = !isInteractive(type) && (inputFile.trim() !== "" || outputFile.trim() !== "");
  const [processes, setProcesses] = useState(draft.processes || 2);
  const multiPassType = type === "standard" || type === "interactive";
  const [passes, setPasses] = useState(draft.passes);
  const [lastPasses, setLastPasses] = useState(draft.passes || 2);

  const changed =
    title !== draft.title ||
    shortName !== draft.short_name ||
    type !== draft.type ||
    grading !== draft.grading ||
    timeLimit !== draft.time_limit_ms ||
    memoryLimit !== draft.memory_limit_mb ||
    mainSolution !== draft.main_solution ||
    inputFile !== draft.input_file ||
    outputFile !== draft.output_file ||
    (namesFile && eitherStreams) !== draft.either_streams ||
    (type === "communication" && processes !== draft.processes) ||
    (multiPassType ? passes : 0) !== draft.passes;

  const handleSave = async () => {
    const ok = await save((current) => ({
      ...current,
      title: title.trim(),
      short_name: shortName.trim(),
      type,
      grading,
      time_limit_ms: timeLimit,
      memory_limit_mb: memoryLimit,
      main_solution: mainSolution,
      input_file: isInteractive(type) ? "" : inputFile.trim(),
      output_file: isInteractive(type) ? "" : outputFile.trim(),
      either_streams: namesFile && eitherStreams,
      processes: type === "communication" ? processes : 0,
      passes: multiPassType ? passes : 0,
    }));
    if (ok) {
      notifications.show({title: "Сохранено", message: "Черновик обновлён", color: "green"});
    }
  };

  return (
    <SectionPaper
      title="Черновик задачи"
      actions={<SaveActions dirty={changed} saving={isSaving} onSave={() => void handleSave()} onReset={onReset} />}
    >
      <Stack gap="md">
        <Grid gutter="md">
          <Grid.Col span={{base: 12, sm: 8}}>
            <TextInput label="Название" value={title} onChange={(e) => setTitle(e.currentTarget.value)} required />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 4}}>
            <TextInput label="Короткое имя" value={shortName} onChange={(e) => setShortName(e.currentTarget.value)} required />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 6}}>
            <Select
              label="Тип задачи"
              data={PROBLEM_TYPE_OPTIONS}
              value={type}
              allowDeselect={false}
              onChange={(value) => setType((value as ProblemDraft["type"] | null) ?? "standard")}
            />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 6}}>
            <Select
              label="Оценивание"
              description="Частичные баллы чекера, интерактора или менеджера считаются только с баллами за тесты"
              data={GRADING_OPTIONS}
              value={grading}
              allowDeselect={false}
              onChange={(value) => setGrading((value as ProblemDraft["grading"] | null) ?? "pass-fail")}
            />
          </Grid.Col>
          {grading === "points" && (
            <Grid.Col span={{base: 12, sm: 6}}>
              <TextInput
                label="Максимальный балл"
                description="Сумма весов всех тестов"
                value={draft.max_score === null ? "—" : formatPoints(draft.max_score)}
                readOnly
              />
            </Grid.Col>
          )}
          <Grid.Col span={{base: 12, sm: 6}}>
            <Stack gap="xs">
              <NumberInput
                label="Ограничение по времени (мс)"
                description={
                  timeLimit === null && rule
                    ? `Сборка берёт самое медленное принятое решение × ${rule.accepted_factor} с шагом ${rule.resolution_ms} мс; итог виден в списке пакетов`
                    : undefined
                }
                value={timeLimit ?? ""}
                disabled={timeLimit === null}
                onChange={(value) => {
                  if (typeof value === "number") {
                    setTimeLimit(value);
                    setLastTimeLimit(value);
                  }
                }}
                min={100}
                max={60000}
                step={100}
              />
              {rule && (
                <Switch
                  label="Вычислять по времени решений"
                  checked={timeLimit === null}
                  onChange={(e) => setTimeLimit(e.currentTarget.checked ? null : lastTimeLimit)}
                />
              )}
            </Stack>
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 6}}>
            <NumberInput
              label="Ограничение по памяти (МБ)"
              value={memoryLimit}
              onChange={(value) => setMemoryLimit(typeof value === "number" ? value : memoryLimit)}
              min={16}
              max={2048}
              step={16}
            />
          </Grid.Col>
          {type === "communication" && (
            <Grid.Col span={{base: 12, sm: 6}}>
              <NumberInput
                label="Число процессов"
                description="Копия i решения получает i аргументом и общается с менеджером-интерактором"
                value={processes}
                onChange={(value) => setProcesses(typeof value === "number" ? value : processes)}
                min={1}
                max={8}
              />
            </Grid.Col>
          )}
          {multiPassType && (
            <Grid.Col span={{base: 12, sm: 6}}>
              <Stack gap="xs">
                <Switch
                  label="Несколько проходов"
                  checked={passes > 0}
                  onChange={(e) => setPasses(e.currentTarget.checked ? lastPasses : 0)}
                />
                {passes > 0 && (
                  <NumberInput
                    label="Наибольшее число проходов"
                    description="Чекер или интерактор просит следующий проход, принимая ответ и записывая nextpass.in"
                    value={passes}
                    onChange={(value) => {
                      if (typeof value === "number") {
                        setPasses(value);
                        setLastPasses(value);
                      }
                    }}
                    min={2}
                    max={32}
                  />
                )}
              </Stack>
            </Grid.Col>
          )}
          {!isInteractive(type) && (
            <>
              <Grid.Col span={{base: 12, sm: 6}}>
                <TextInput
                  label="Входной файл"
                  placeholder="стандартный ввод"
                  value={inputFile}
                  onChange={(e) => setInputFile(e.currentTarget.value)}
                />
              </Grid.Col>
              <Grid.Col span={{base: 12, sm: 6}}>
                <TextInput
                  label="Выходной файл"
                  placeholder="стандартный вывод"
                  value={outputFile}
                  onChange={(e) => setOutputFile(e.currentTarget.value)}
                />
              </Grid.Col>
              {namesFile && (
                <Grid.Col span={12}>
                  <Switch
                    label="Разрешить и стандартные потоки"
                    description="Решение может читать стандартный ввод и писать в стандартный вывод вместо файлов; записанный выходной файл важнее вывода"
                    checked={eitherStreams}
                    onChange={(e) => setEitherStreams(e.currentTarget.checked)}
                  />
                </Grid.Col>
              )}
            </>
          )}
        </Grid>

        <Divider label="Компоненты сборки" labelPosition="left" />
        <Grid gutter="md">
          <Grid.Col span={{base: 12, sm: 6}}>
            <Select
              label="Главное решение"
              placeholder="Не выбрано"
              clearable
              data={draft.solutions.map((s) => ({value: s.name, label: s.name}))}
              value={mainSolution}
              onChange={setMainSolution}
            />
          </Grid.Col>
        </Grid>
        <Text size="xs" c="dimmed">
          Главное решение формирует ответы для тестов в режиме «генерируется». Чекер и интерактор у
          задачи единственные и задаются на своих вкладках.
        </Text>
      </Stack>
    </SectionPaper>
  );
};

const CatalogSettings = ({problemId}: Props): ReactNode => {
  const queryClient = useQueryClient();
  const [isPending, startTransition] = useTransition();
  const {data} = useQuery({
    queryKey: ["problem", problemId],
    queryFn: () => unwrap(api.GET("/problems/{id}", {params: {path: {id: problemId}}})),
  });
  const isTemplate = data?.problem.is_template ?? false;

  const toggle = (checked: boolean) => {
    startTransition(async () => {
      const {error} = await api.PATCH("/problems/{id}", {
        params: {path: {id: problemId}},
        body: {is_template: checked},
      });
      if (error) {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(error, "Не удалось обновить настройки шаблона"),
          color: "red",
        });
        return;
      }
      await queryClient.invalidateQueries({queryKey: ["problem", problemId]});
    });
  };

  return (
    <SectionPaper title="Каталог">
      <Switch
        label="Шаблонная задача (доступна при создании других задач)"
        description="Для шаблона требуется хотя бы один успешно собранный пакет"
        checked={isTemplate}
        disabled={!data || isPending}
        onChange={(event) => toggle(event.currentTarget.checked)}
      />
    </SectionPaper>
  );
};

const ForkSection = ({problemId}: Props): ReactNode => {
  const navigate = useNavigate();
  const [title, setTitle] = useState("");
  const [loading, setLoading] = useState(false);
  const {data} = useQuery({
    queryKey: ["problem", problemId],
    queryFn: () => unwrap(api.GET("/problems/{id}", {params: {path: {id: problemId}}})),
  });

  const fork = async (): Promise<void> => {
    if (!data) {
      return;
    }
    const {problem} = data;
    setLoading(true);
    const {data: created, error} = await api.POST("/problems", {
      params: {
        query: {title: title.trim() || problem.title, organization_id: problem.organization_id, template_id: problemId},
      },
    });
    setLoading(false);
    if (error) {
      notifications.show({title: "Ошибка", message: problemMessage(error, "Не удалось создать копию"), color: "red"});
      return;
    }
    navigate(`/${problem.organization_login}/problems/${created.id}`);
  };

  return (
    <SectionPaper title="Копия">
      <Stack gap="sm">
        <Text size="sm" c="dimmed">
          Новая задача в этой организации из последнего собранного пакета. Вы станете её владельцем,
          оригинал не изменится.
        </Text>
        <Group align="flex-end">
          <TextInput
            label="Название копии"
            placeholder={data?.problem.title}
            value={title}
            onChange={(e) => setTitle(e.currentTarget.value)}
            style={{flex: 1}}
          />
          <Button variant="default" loading={loading} disabled={!data} onClick={() => void fork()}>
            Создать копию
          </Button>
        </Group>
      </Stack>
    </SectionPaper>
  );
};

export const WorkshopGeneralTab = ({problemId}: Props): ReactNode => {
  const [resets, setResets] = useState(0);
  return (
    <Box p="lg">
      <Stack gap="lg" maw={900} mx="auto">
        <DraftGate problemId={problemId}>
          {(draft) => (
            <DraftForm
              key={`${draft.revision}-${resets}`}
              draft={draft}
              problemId={problemId}
              onReset={() => setResets((n) => n + 1)}
            />
          )}
        </DraftGate>
        <CatalogSettings problemId={problemId} />
        <ForkSection problemId={problemId} />
      </Stack>
    </Box>
  );
};
