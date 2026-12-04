import {Alert, Anchor, Badge, Button, Container, Group, Loader, Paper, Stack, Text, ThemeIcon, Title} from "@mantine/core";
import {IconCircleCheck, IconCircleDashed, IconCircleX} from "@tabler/icons-react";
import {useCallback, useEffect, useState} from "react";
import {Link, useNavigate, useParams} from "react-router-dom";

import {DefaultLayout} from "@/components/shared/DefaultLayout";
import {QueryState} from "@/components/shared/QueryState";
import {useSession} from "@/contexts/SessionContext";
import {useProblemImportEvents} from "@/hooks/useProblemImportEvents";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ProblemImport, ProblemImportStage} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

const STAGES: Record<ProblemImportStage["name"], string> = {
  extract: "Распаковка архива",
  read: "Чтение пакета",
  convert: "Конвертация",
  upload: "Сохранение файлов",
  save: "Создание задач",
};

const COUNTERS: Record<ProblemImportStage["counters"][number]["name"], string> = {
  statements: "условия",
  tests: "тесты",
  files: "файлы",
};

const STATUS: Record<ProblemImport["status"], {color: string; label: string}> = {
  running: {color: "blue", label: "Идёт"},
  done: {color: "green", label: "Готово"},
  failed: {color: "red", label: "Ошибка"},
  interrupted: {color: "orange", label: "Прерван"},
};

const duration = (from?: string, to?: string, now = Date.now()): string => {
  if (!from) {
    return "";
  }
  const seconds = Math.max(0, Math.round(((to ? Date.parse(to) : now) - Date.parse(from)) / 1000));
  return seconds < 60 ? `${seconds} с` : `${Math.floor(seconds / 60)} мин ${seconds % 60} с`;
};

type RowProps = {stage: ProblemImportStage; status: ProblemImport["status"]; ended?: string; now: number};

const StageRow = ({stage, status, ended, now}: RowProps): ReactNode => {
  const active = Boolean(stage.started_at && !stage.finished_at);
  let icon = <ThemeIcon variant="transparent" color="gray"><IconCircleDashed size={20} /></ThemeIcon>;
  if (stage.finished_at) {
    icon = <ThemeIcon variant="transparent" color="green"><IconCircleCheck size={20} /></ThemeIcon>;
  } else if (active && status === "running") {
    icon = <ThemeIcon variant="transparent"><Loader size={16} /></ThemeIcon>;
  } else if (active) {
    icon = <ThemeIcon variant="transparent" color="red"><IconCircleX size={20} /></ThemeIcon>;
  }
  const counters = stage.counters.filter((c) => c.total > 0).map((c) => `${COUNTERS[c.name]} ${c.done}/${c.total}`);
  return (
    <Group justify="space-between" wrap="nowrap" px="md" py="sm">
      <Group gap="sm" wrap="nowrap">
        {icon}
        <div>
          <Text fw={active ? 600 : 400} c={stage.started_at ? undefined : "dimmed"}>{STAGES[stage.name]}</Text>
          {counters.length > 0 && <Text size="xs" c="dimmed">{counters.join(" · ")}</Text>}
        </div>
      </Group>
      <Text size="sm" c="dimmed" ff="monospace">
        {duration(stage.started_at, stage.finished_at ?? (status === "running" ? undefined : ended ?? stage.started_at), now)}
      </Text>
    </Group>
  );
};

const ImportPage = (): ReactNode => {
  const {slug, import_id} = useParams() as {slug: string; import_id: string};
  const {user} = useSession();
  const navigate = useNavigate();
  // Polling catches a running import whose server stopped, which no event reports.
  const query = api.useQuery("get", "/problem-imports/{id}", {params: {path: {id: import_id}}}, {
    refetchInterval: (q) => (q.state.data?.status === "running" ? 10_000 : false),
  });
  const imp = query.data;
  const running = imp?.status === "running";
  const {refetch} = query;
  useProblemImportEvents(import_id, running, useCallback(() => void refetch(), [refetch]));

  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!running) {
      return;
    }
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [running]);

  const single = imp?.status === "done" && imp.problems.length === 1 ? imp.problems[0] : undefined;
  useEffect(() => {
    if (single) {
      navigate(`/${slug}/problems/${single.id}`, {replace: true});
    }
  }, [single, slug, navigate]);

  if (!imp) {
    return (
      <DefaultLayout headerUser={user}>
        <QueryState error={query.error} />
      </DefaultLayout>
    );
  }
  return (
    <DefaultLayout headerUser={user}>
      <title>{`Импорт ${imp.archive_name}`}</title>
      <Container size="md" py="xl">
        <Stack gap="lg">
          <Group justify="space-between" align="flex-end">
            <div>
              <Title order={2}>Импорт пакета</Title>
              <Text c="dimmed">{imp.archive_name}</Text>
            </div>
            <Group gap="sm">
              <Text size="sm" c="dimmed" ff="monospace">{duration(imp.created_at, imp.finished_at, now)}</Text>
              <Badge color={STATUS[imp.status].color} variant="light">{STATUS[imp.status].label}</Badge>
            </Group>
          </Group>

          <Paper withBorder radius="md">
            <Stack gap={0}>
              {imp.stages.map((stage) => (
                <StageRow key={stage.name} stage={stage} status={imp.status} ended={imp.finished_at} now={now} />
              ))}
            </Stack>
          </Paper>

          {imp.status === "failed" && (
            <Alert color="red" variant="light" title="Импорт не удался">{problemMessage(imp.error)}</Alert>
          )}
          {imp.status === "interrupted" && (
            <Alert color="orange" variant="light" title="Импорт прерван">
              Сервер перезапустился во время импорта. Загрузите архив ещё раз.
            </Alert>
          )}
          {imp.status === "done" && imp.problems.length > 1 && (
            <Alert color="green" variant="light" title={`Создано задач: ${imp.problems.length}`}>
              <Stack gap={4}>
                {imp.problems.map((p) => (
                  <Anchor key={p.id} component={Link} to={`/${slug}/problems/${p.id}`}>{p.title}</Anchor>
                ))}
              </Stack>
            </Alert>
          )}
          {(imp.status === "failed" || imp.status === "interrupted") && (
            <Group>
              <Button component={Link} to={`/${slug}/problems/new`}>Импортировать другой архив</Button>
            </Group>
          )}
        </Stack>
      </Container>
    </DefaultLayout>
  );
};

export default ImportPage;
