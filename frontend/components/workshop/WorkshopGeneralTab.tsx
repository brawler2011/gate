import {Alert, Button, Divider, Grid, MultiSelect, NumberInput, Select, Stack, Switch, Text, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconAlertTriangle} from "@tabler/icons-react";
import {useQuery, useQueryClient} from "@tanstack/react-query";
import {useState, useTransition} from "react";
import {useParams} from "react-router-dom";

import {useTagOptions} from "@/components/problems/BankFilters";
import {DeleteProblemModal, useDeleteProblem} from "@/components/problems/DeleteProblemModal";
import {SaveActions} from "@/components/shared/SaveActions";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {http, unwrap} from "@/lib/api";
import {rating, ratingHint, validRating} from "@/lib/bankSearch";
import {problemMessage} from "@/lib/problemText";

import {DraftGate} from "./draft/DraftGate";
import {formatPoints, isInteractive} from "./draft/draftOps";
import {useSaveDraft} from "./draft/useDraft";
import {useWorkshopDirty} from "./WorkshopContext";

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
  const tagOptions = useTagOptions();
  const [tags, setTags] = useState(draft.tags ?? []);
  const [difficulty, setDifficulty] = useState(draft.difficulty);
  const invalidRating = difficulty !== undefined && !validRating(difficulty);
  const [origin, setOrigin] = useState(draft.origin ?? {name: ""});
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
    tags.join() !== (draft.tags ?? []).join() ||
    difficulty !== draft.difficulty ||
    origin.name !== (draft.origin?.name ?? "") ||
    origin.id !== draft.origin?.id ||
    origin.url !== draft.origin?.url ||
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

  useWorkshopDirty("general", changed);

  const handleSave = async () => {
    const ok = await save((current) => ({
      ...current,
      title: title.trim(),
      tags,
      difficulty,
      origin: origin.name.trim() ? origin : undefined,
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
      actions={<SaveActions disabled={invalidRating} dirty={changed} saving={isSaving}
        onSave={() => void handleSave()} onReset={onReset} />}
    >
      <Stack gap="md">
        <Grid gutter="md">
          <Grid.Col span={12}>
            <TextInput label="Название" value={title} onChange={(e) => setTitle(e.currentTarget.value)} required />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 8}}>
            <MultiSelect searchable clearable label="Алгоритмы" description="Укажите основные идеи решения, включая альтернативные."
              {...tagOptions} value={tags} onChange={setTags} />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 4}}>
            <NumberInput label="Сложность" description={ratingHint} {...rating} error={invalidRating && "Некорректная сложность"}
              value={difficulty ?? ""} onChange={(n) => setDifficulty(typeof n === "number" ? n : undefined)} />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 4}}>
            <TextInput label="Источник" description={draft.origin && !origin.name.trim() ? "При сохранении источник, номер и ссылка будут удалены" : undefined} value={origin.name} onChange={(e) => setOrigin({...origin, name: e.currentTarget.value})} />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 3}}>
            <TextInput label="Номер задачи" disabled={!origin.name.trim()} value={origin.id ?? ""} onChange={(e) => setOrigin({...origin, id: e.currentTarget.value})} />
          </Grid.Col>
          <Grid.Col span={{base: 12, sm: 5}}>
            <TextInput label="Ссылка на источник" disabled={!origin.name.trim()} value={origin.url ?? ""} onChange={(e) => setOrigin({...origin, url: e.currentTarget.value})} />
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
                value={draft.max_score === null ? "—" : formatPoints(draft.max_score)}
                readOnly
              />
            </Grid.Col>
          )}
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

        <Divider label="Лимиты и ввод-вывод" labelPosition="left" />
        <Grid gutter="md">
          <Grid.Col span={{base: 12, sm: 6}}>
            <Stack gap="xs">
              <NumberInput
                label="Ограничение по времени (мс)"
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
                  size="xs"
                  label={`Вычислять по решениям (×${rule.accepted_factor}, шаг ${rule.resolution_ms} мс)`}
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
          {!isInteractive(type) && (
            <>
              <Grid.Col span={{base: 12, sm: 6}}>
                <TextInput
                  label="Входной файл"
                  placeholder="stdin"
                  value={inputFile}
                  onChange={(e) => setInputFile(e.currentTarget.value)}
                />
              </Grid.Col>
              <Grid.Col span={{base: 12, sm: 6}}>
                <TextInput
                  label="Выходной файл"
                  placeholder="stdout"
                  value={outputFile}
                  onChange={(e) => setOutputFile(e.currentTarget.value)}
                />
              </Grid.Col>
              {namesFile && (
                <Grid.Col span={12}>
                  <Switch
                    size="xs"
                    label="Разрешить также stdin/stdout"
                    checked={eitherStreams}
                    onChange={(e) => setEitherStreams(e.currentTarget.checked)}
                  />
                </Grid.Col>
              )}
            </>
          )}
          {type === "communication" && (
            <Grid.Col span={{base: 12, sm: 6}}>
              <NumberInput
                label="Число процессов"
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
                    label="Максимум проходов"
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
        </Grid>
      </Stack>
    </SectionPaper>
  );
};

const PROBLEM_VISIBILITY_OPTIONS = [
  {value: "private", label: "Приватная"},
  {value: "shared", label: "Дружественные организации"},
  {value: "public", label: "Публичная"},
];

const CatalogSettings = ({problemId}: Props): ReactNode => {
  const queryClient = useQueryClient();
  const [isPending, startTransition] = useTransition();
  const {data} = useQuery({
    queryKey: ["problem", problemId],
    queryFn: () => unwrap(http.GET("/problems/{id}", {params: {path: {id: problemId}}})),
  });
  const storedTemplate = data?.problem.is_template ?? false;
  const storedVisibility = data?.problem.visibility ?? "private";
  const canEdit = data?.problem.permissions.edit ?? false;

  const [draftVisibility, setDraftVisibility] = useState<string | null>(null);
  const [draftTemplate, setDraftTemplate] = useState<boolean | null>(null);

  const visibility = draftVisibility ?? storedVisibility;
  const isTemplate = draftTemplate ?? storedTemplate;
  const dirty = Boolean(data) && (visibility !== storedVisibility || isTemplate !== storedTemplate);
  useWorkshopDirty("catalog", dirty);

  const handleSave = () => {
    const body: {is_template?: boolean; visibility?: string} = {};
    if (visibility !== storedVisibility) {
      body.visibility = visibility;
    }
    if (isTemplate !== storedTemplate) {
      body.is_template = isTemplate;
    }
    startTransition(async () => {
      const {error} = await http.PATCH("/problems/{id}", {
        params: {path: {id: problemId}},
        body,
      });
      if (error) {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(error, "Не удалось обновить настройки каталога"),
          color: "red",
        });
        return;
      }
      setDraftVisibility(null);
      setDraftTemplate(null);
      await queryClient.invalidateQueries({queryKey: ["problem", problemId]});
      notifications.show({title: "Сохранено", message: "Настройки каталога обновлены", color: "green"});
    });
  };

  return (
    <SectionPaper
      title="Каталог"
      actions={
        <SaveActions
          dirty={dirty}
          saving={isPending}
          disabled={!data || !canEdit}
          onSave={handleSave}
          onReset={() => {
            setDraftVisibility(null);
            setDraftTemplate(null);
          }}
        />
      }
    >
      <Grid gutter="md" align="flex-end">
        <Grid.Col span={{base: 12, sm: 6}}>
          <Select
            label="Видимость"
            data={PROBLEM_VISIBILITY_OPTIONS}
            value={visibility}
            allowDeselect={false}
            disabled={!data || !canEdit || isPending}
            onChange={(value) => value && setDraftVisibility(value)}
          />
        </Grid.Col>
        <Grid.Col span={{base: 12, sm: 6}}>
          <Switch
            label="Шаблонная задача"
            checked={isTemplate}
            disabled={!data || !canEdit || isPending}
            mb={6}
            onChange={(event) => setDraftTemplate(event.currentTarget.checked)}
          />
        </Grid.Col>
      </Grid>
    </SectionPaper>
  );
};

const ProblemDangerZone = ({problemId}: Props): ReactNode => {
  const {slug} = useParams<{slug?: string}>();
  const [deleteOpened, setDeleteOpened] = useState(false);
  const {data} = useQuery({
    queryKey: ["problem", problemId],
    queryFn: () => unwrap(http.GET("/problems/{id}", {params: {path: {id: problemId}}})),
  });
  const orgSlug = slug ?? data?.problem.organization_login;
  const deleteProblem = useDeleteProblem(problemId, orgSlug);

  if (!data?.problem.permissions.delete) {
    return null;
  }

  return (
    <>
      <Alert color="red" title="Опасная зона" icon={<IconAlertTriangle size={16} />}>
        <Stack gap="sm">
          <Text size="sm">
            Удаление задачи необратимо. Все данные задачи, включая тесты, решения и генераторы,
            будут безвозвратно удалены.
          </Text>
          <Button
            variant="default"
            onClick={() => setDeleteOpened(true)}
            w="fit-content"
            styles={{root: {color: "var(--mantine-color-red-5)"}}}
          >
            Удалить задачу
          </Button>
        </Stack>
      </Alert>

      <DeleteProblemModal
        opened={deleteOpened}
        onClose={() => setDeleteOpened(false)}
        problem={{id: problemId, title: data.problem.title}}
        onSubmit={deleteProblem}
      />
    </>
  );
};

export const WorkshopGeneralTab = ({problemId}: Props): ReactNode => {
  const [resets, setResets] = useState(0);
  return (
    <Stack gap="lg" maw={960} mx="auto" w="100%">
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
      <ProblemDangerZone problemId={problemId} />
    </Stack>
  );
};
