import {
  Alert,
  Badge,
  Button,
  Card,
  Divider,
  Group,
  Loader,
  NumberInput,
  Progress,
  ScrollArea,
  SegmentedControl,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Tabs,
  Text,
  TextInput,
  Title,
} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {
  IconAlertTriangle,
  IconBan,
  IconGitCompare,
  IconPlayerPlay,
  IconRefresh,
  IconRobot,
  IconSearch,
  IconShieldCheck,
} from "@tabler/icons-react";
import {useQueryClient} from "@tanstack/react-query";
import {useEffect, useMemo, useState, type ReactNode} from "react";
import {useParams} from "react-router-dom";

import {QueryState} from "@/components/shared/QueryState";
import {
  SubmissionSanctionsModal,
  type SanctionActionType,
} from "@/components/submissions/SubmissionSanctionsModal";
import {useContestData} from "@/hooks/useContestData";
import {api, http} from "@/lib/api";
import {numberToLetters} from "@/lib/lib";

import {IntegrityCodeView} from "./IntegrityCodeView";
import {IntegrityReferencesTab} from "./IntegrityReferencesTab";

import type {
  IntegrityContestFormat,
  IntegrityLevel,
  IntegrityPair,
  IntegritySubmission,
  IntegritySuspect,
} from "@/contracts/core/v1/schema";

const levelColor = (level: IntegrityLevel): string => {
  return level === "HIGH" ? "red" : "yellow";
};

const levelLabel = (level: IntegrityLevel): string => {
  return level === "HIGH" ? "Высокий приоритет" : "Проверка";
};

const formatDateTime = (iso?: string): string => {
  if (!iso) {
    return "—";
  }
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("ru-RU");
};

const IntegrityPage = (): ReactNode => {
  const {slug, contestLogin} = useParams() as {slug: string; contestLogin: string};
  const contestQuery = useContestData(slug, contestLogin);
  const queryClient = useQueryClient();

  const contest = contestQuery.data?.response.contest;
  const contestId = contest?.id ?? "";
  const canManage = Boolean(contest?.permissions.manage);

  const settingsQuery = api.useQuery(
    "get",
    "/contests/{contest_id}/integrity/settings",
    {params: {path: {contest_id: contestId}}},
    {enabled: Boolean(contestId) && canManage},
  );
  const referencesQuery = api.useQuery(
    "get",
    "/contests/{contest_id}/integrity/references",
    {params: {path: {contest_id: contestId}}},
    {enabled: Boolean(contestId) && canManage},
  );
  const runsQuery = api.useQuery(
    "get",
    "/contests/{contest_id}/integrity/runs",
    {params: {path: {contest_id: contestId}}},
    {
      enabled: Boolean(contestId) && canManage,
      refetchInterval: (query) => {
        const runs = query.state.data?.runs ?? [];
        const active = runs.some((r) => r.status === "queued" || r.status === "running");
        return active ? 2000 : false;
      },
    },
  );

  const runs = runsQuery.data?.runs ?? [];
  const [selectedRunId, setSelectedRunId] = useState<string>("");
  const activeRunId = selectedRunId || runs[0]?.id || "";

  const runDetailQuery = api.useQuery(
    "get",
    "/contests/{contest_id}/integrity/runs/{run_id}",
    {params: {path: {contest_id: contestId, run_id: activeRunId}}},
    {
      enabled: Boolean(contestId) && Boolean(activeRunId) && canManage,
      refetchInterval: (query) => {
        const st = query.state.data?.run.status;
        return st === "queued" || st === "running" ? 2000 : false;
      },
    },
  );

  // Settings local form state
  const [contestFormat, setContestFormat] = useState<IntegrityContestFormat>("onsite");
  const [minScore, setMinScore] = useState<number>(0);
  const [minSolved, setMinSolved] = useState<number>(1);
  const [savingSettings, setSavingSettings] = useState(false);
  const [startingRun, setStartingRun] = useState(false);

  useEffect(() => {
    if (settingsQuery.data) {
      setContestFormat(settingsQuery.data.contest_format);
      setMinScore(settingsQuery.data.priority_min_score);
      setMinSolved(settingsQuery.data.priority_min_solved);
    }
  }, [settingsQuery.data]);

  // UI tabs and selection state
  const [activeTab, setActiveTab] = useState<string>("summary");
  const [levelFilter, setLevelFilter] = useState<string>("all");
  const [priorityOnly, setPriorityOnly] = useState<string>("all");
  const [searchQuery, setSearchQuery] = useState("");
  const [selectedSuspectId, setSelectedSuspectId] = useState<string>("");
  const [selectedSubId, setSelectedSubId] = useState<string>("");
  const [selectedPairIdx, setSelectedPairIdx] = useState<number>(0);

  // Sanctions modal state
  const [sanctionAction, setSanctionAction] = useState<SanctionActionType | null>(null);
  const [sanctionTarget, setSanctionTarget] = useState<{
    submissionId?: string;
    userId?: string;
    problemId?: string;
    username?: string;
    problemTitle?: string;
  }>({});

  const problems = useMemo(() => {
    return (contestQuery.data?.response.problems ?? []).map((p) => ({
      id: p.problem_id,
      code: numberToLetters(p.position),
      title: p.title,
    }));
  }, [contestQuery.data?.response.problems]);

  const problemById = useMemo(() => {
    return new Map(problems.map((p) => [p.id, p]));
  }, [problems]);

  const runDetail = runDetailQuery.data;
  const report = runDetail?.report;
  const submissionsMap = useMemo(() => runDetail?.submissions ?? {}, [runDetail?.submissions]);
  const referencesMap = runDetail?.references ?? {};

  const loginByUserId = useMemo(() => {
    return new Map((report?.suspects ?? []).map((s) => [s.user_id, s.login]));
  }, [report?.suspects]);

  const userLabel = (uid: string): string => loginByUserId.get(uid) ?? uid;

  const filteredSuspects = useMemo(() => {
    const list = report?.suspects ?? [];
    const q = searchQuery.trim().toLowerCase();
    return list.filter((s) => {
      if (levelFilter !== "all" && s.level !== levelFilter) {
        return false;
      }
      if (priorityOnly === "priority" && !s.priority) {
        return false;
      }
      if (q) {
        const hay = `${s.login} ${s.display_name} ${s.reasons.join(" ")}`.toLowerCase();
        if (!hay.includes(q)) {
          return false;
        }
      }
      return true;
    });
  }, [report?.suspects, levelFilter, priorityOnly, searchQuery]);

  const activeSuspect: IntegritySuspect | undefined = useMemo(() => {
    if (filteredSuspects.length === 0) {
      return undefined;
    }
    return filteredSuspects.find((s) => s.user_id === selectedSuspectId) ?? filteredSuspects[0];
  }, [filteredSuspects, selectedSuspectId]);

  const suspectSubmissions: IntegritySubmission[] = useMemo(() => {
    if (!activeSuspect) {
      return [];
    }
    return Object.values(submissionsMap)
      .filter((s) => s.user_id === activeSuspect.user_id)
      .sort((a, b) => new Date(a.submitted_at).getTime() - new Date(b.submitted_at).getTime());
  }, [activeSuspect, submissionsMap]);

  const activeSubmission: IntegritySubmission | undefined = useMemo(() => {
    if (suspectSubmissions.length === 0) {
      return undefined;
    }
    if (selectedSubId) {
      const found = suspectSubmissions.find((s) => s.id === selectedSubId);
      if (found) {
        return found;
      }
    }
    if (activeSuspect?.best_submission_id) {
      const best = suspectSubmissions.find((s) => s.id === activeSuspect.best_submission_id);
      if (best) {
        return best;
      }
    }
    return suspectSubmissions[0];
  }, [suspectSubmissions, selectedSubId, activeSuspect]);

  const suspectPairs = useMemo(() => {
    if (!activeSuspect || !report) {
      return [];
    }
    return report.pairs
      .map((pair, index) => ({pair, index}))
      .filter(
        ({pair}) =>
          pair.user1_id === activeSuspect.user_id ||
          (!pair.is_reference_match && pair.user2_id === activeSuspect.user_id),
      );
  }, [activeSuspect, report]);

  const activePair: IntegrityPair | undefined = report?.pairs[selectedPairIdx] ?? report?.pairs[0];

  if (!contestQuery.data) {
    return <QueryState error={contestQuery.error} />;
  }

  if (!canManage) {
    return (
      <Alert color="red" icon={<IconAlertTriangle size={18} />} title="Нет доступа">
        Раздел проверки на списывание доступен только организаторам и жюри контеста.
      </Alert>
    );
  }

  const handleSaveSettings = async (): Promise<void> => {
    setSavingSettings(true);
    const {error} = await http.PUT("/contests/{contest_id}/integrity/settings", {
      params: {path: {contest_id: contestId}},
      body: {
        contest_format: contestFormat,
        priority_min_score: minScore,
        priority_min_solved: minSolved,
      },
    });
    setSavingSettings(false);
    if (error) {
      notifications.show({
        color: "red",
        title: "Ошибка сохранения",
        message: error.detail || "Не удалось сохранить настройки проверки.",
      });
      return;
    }
    notifications.show({
      color: "green",
      title: "Настройки сохранены",
      message: "Параметры проверки обновлены.",
    });
    await queryClient.invalidateQueries({
      queryKey: ["get", "/contests/{contest_id}/integrity/settings"],
    });
  };

  const handleStartRun = async (): Promise<void> => {
    setStartingRun(true);
    const {data, error} = await http.POST("/contests/{contest_id}/integrity/runs", {
      params: {path: {contest_id: contestId}},
    });
    setStartingRun(false);
    if (error || !data) {
      notifications.show({
        color: "red",
        title: "Не удалось запустить проверку",
        message: error?.detail || "Ошибка постановки проверки в очередь.",
      });
      return;
    }
    setSelectedRunId(data.id);
    notifications.show({
      color: "blue",
      title: "Проверка запущена",
      message: "Анализ посылок (включая CE и ИИ-эталоны) выполняется в фоне.",
    });
    await queryClient.invalidateQueries({
      queryKey: ["get", "/contests/{contest_id}/integrity/runs"],
    });
  };

  const refreshRun = async (): Promise<void> => {
    await queryClient.invalidateQueries({
      queryKey: ["get", "/contests/{contest_id}/integrity/runs/{run_id}"],
    });
  };

  const summary = report?.summary ?? runDetail?.run.summary;
  const runStatus = runDetail?.run.status;

  return (
    <Stack gap="md">
      <Card withBorder radius="md" p="md">
        <Group justify="space-between" align="flex-end" wrap="wrap" gap="md">
          <Stack gap={4}>
            <Group gap="xs">
              <IconShieldCheck size={22} />
              <Title order={3}>Проверка на списывание и ИИ</Title>
            </Group>
            <Text size="sm" c="dimmed">
              AST-кластеризация (включая CE и ИИ-эталоны), форензика перепечатки и статистические
              аномалии.
            </Text>
          </Stack>

          <Group align="flex-end" gap="sm" wrap="wrap">
            <Stack gap={4}>
              <Text size="xs" fw={500}>Формат контеста</Text>
              <SegmentedControl
                size="xs"
                value={contestFormat}
                onChange={(val) => {
                  if (val === "onsite" || val === "online") {
                    setContestFormat(val);
                  }
                }}
                data={[
                  {label: "Очный", value: "onsite"},
                  {label: "Онлайн", value: "online"},
                ]}
              />
            </Stack>
            <NumberInput
              label="Приоритет: OK ≥"
              size="xs"
              w={115}
              min={0}
              value={minSolved}
              onChange={(v) => setMinSolved(typeof v === "number" ? v : 0)}
            />
            <NumberInput
              label="или баллы ≥"
              size="xs"
              w={115}
              min={0}
              value={minScore}
              onChange={(v) => setMinScore(typeof v === "number" ? v : 0)}
            />
            <Button
              size="xs"
              variant="default"
              loading={savingSettings}
              onClick={() => {
                void handleSaveSettings();
              }}
            >
              Сохранить
            </Button>
            <Button
              size="xs"
              leftSection={<IconPlayerPlay size={14} />}
              loading={startingRun}
              onClick={() => {
                void handleStartRun();
              }}
            >
              Запустить проверку
            </Button>
          </Group>
        </Group>

        {runs.length > 0 && (
          <Group mt="md" justify="space-between" wrap="wrap" gap="sm">
            <Select
              size="xs"
              w={380}
              label="Запуск проверки"
              value={activeRunId}
              onChange={(val) => {
                if (val) {
                  setSelectedRunId(val);
                  setSelectedSuspectId("");
                  setSelectedSubId("");
                  setSelectedPairIdx(0);
                }
              }}
              data={runs.map((r) => ({
                value: r.id,
                label: `${formatDateTime(r.created_at)} · ${r.contest_format} · ${r.status} (подозр.: ${r.summary.suspects_total ?? 0})`,
              }))}
            />
            <Button
              size="xs"
              variant="subtle"
              leftSection={<IconRefresh size={14} />}
              onClick={() => {
                void refreshRun();
              }}
            >
              Обновить
            </Button>
          </Group>
        )}
      </Card>

      {(runStatus === "queued" || runStatus === "running") && (
        <Alert color="blue" icon={<Loader size="xs" />} title="Идёт анализ контеста">
          Воркер анализирует посылки, строит AST-кластеры и считает статистические аномалии. Страница
          обновится автоматически.
        </Alert>
      )}

      {runStatus === "failed" && (
        <Alert color="red" icon={<IconAlertTriangle size={18} />} title="Ошибка проверки">
          {runDetail?.run.error_message || "Сервис анализа вернул ошибку."}
        </Alert>
      )}

      {summary && runStatus === "completed" && (
        <SimpleGrid cols={{base: 2, sm: 3, md: 5}} spacing="sm">
          <Card withBorder radius="md" p="sm">
            <Text size="xs" c="dimmed">Приоритет: Явные</Text>
            <Text size="xl" fw={700} c="red">{summary.priority_high ?? 0}</Text>
          </Card>
          <Card withBorder radius="md" p="sm">
            <Text size="xs" c="dimmed">Приоритет: На проверку</Text>
            <Text size="xl" fw={700} c="yellow.8">{summary.priority_review ?? 0}</Text>
          </Card>
          <Card withBorder radius="md" p="sm">
            <Text size="xs" c="dimmed">Кластеры / Пары</Text>
            <Text size="xl" fw={700}>
              {summary.clusters_total ?? 0} / {summary.pairs_total ?? 0}
            </Text>
          </Card>
          <Card withBorder radius="md" p="sm">
            <Text size="xs" c="dimmed">Совпадений с ИИ-эталонами</Text>
            <Text size="xl" fw={700} c="violet">{summary.reference_matches ?? 0}</Text>
          </Card>
          <Card withBorder radius="md" p="sm">
            <Text size="xs" c="dimmed">Посылок / Эталонов</Text>
            <Text size="xl" fw={700}>
              {summary.total_submissions ?? 0} / {summary.reference_submissions ?? 0}
            </Text>
          </Card>
        </SimpleGrid>
      )}

      <Tabs value={activeTab} onChange={(val) => setActiveTab(val || "summary")}>
        <Tabs.List>
          <Tabs.Tab value="summary" leftSection={<IconShieldCheck size={15} />}>
            Сводка нарушителей ({report?.suspects.length ?? 0})
          </Tabs.Tab>
          <Tabs.Tab value="pairs" leftSection={<IconGitCompare size={15} />}>
            Пары и кластеры ({report?.pairs.length ?? 0})
          </Tabs.Tab>
          <Tabs.Tab value="references" leftSection={<IconRobot size={15} />}>
            Эталоны и ИИ-решения ({referencesQuery.data?.references.length ?? 0})
          </Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="summary" pt="md">
          {!report ? (
            <Card withBorder radius="md" p="xl">
              <Text ta="center" c="dimmed">
                Запустите проверку контеста, чтобы увидеть отчёт по нарушителям.
              </Text>
            </Card>
          ) : (
            <Stack gap="sm">
              <Group gap="sm" wrap="wrap">
                <Select
                  size="xs"
                  w={180}
                  value={levelFilter}
                  onChange={(v) => setLevelFilter(v || "all")}
                  data={[
                    {value: "all", label: "Все уровни"},
                    {value: "HIGH", label: "Только явные"},
                    {value: "REVIEW", label: "Только на проверку"},
                  ]}
                />
                <Select
                  size="xs"
                  w={200}
                  value={priorityOnly}
                  onChange={(v) => setPriorityOnly(v || "all")}
                  data={[
                    {value: "all", label: "Все участники"},
                    {value: "priority", label: "Только приоритетные"},
                  ]}
                />
                <TextInput
                  size="xs"
                  w={280}
                  placeholder="Поиск по логину, имени или уликам"
                  leftSection={<IconSearch size={14} />}
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.currentTarget.value)}
                />
              </Group>

              <SimpleGrid cols={{base: 1, lg: 2}} spacing="md">
                <Card withBorder radius="md" p={0}>
                  <ScrollArea h={560}>
                    <Table striped highlightOnHover>
                      <Table.Thead>
                        <Table.Tr>
                          <Table.Th>Уровень</Table.Th>
                          <Table.Th>Участник</Table.Th>
                          <Table.Th>Категории</Table.Th>
                          <Table.Th ta="right">Риск</Table.Th>
                          <Table.Th ta="right">Баллы</Table.Th>
                        </Table.Tr>
                      </Table.Thead>
                      <Table.Tbody>
                        {filteredSuspects.length === 0 ? (
                          <Table.Tr>
                            <Table.Td colSpan={5}>
                              <Text ta="center" c="dimmed" py="md">
                                Нарушителей по выбранному фильтру не найдено
                              </Text>
                            </Table.Td>
                          </Table.Tr>
                        ) : (
                          filteredSuspects.map((s) => {
                            const isSelected = activeSuspect?.user_id === s.user_id;
                            return (
                              <Table.Tr
                                key={s.user_id}
                                style={{
                                  cursor: "pointer",
                                  background: isSelected ? "var(--mantine-color-blue-light)" : undefined,
                                }}
                                onClick={() => {
                                  setSelectedSuspectId(s.user_id);
                                  setSelectedSubId("");
                                }}
                              >
                                <Table.Td>
                                  <Badge color={levelColor(s.level)} variant="light" size="sm">
                                    {levelLabel(s.level)}
                                  </Badge>
                                </Table.Td>
                                <Table.Td>
                                  <Text size="sm" fw={600}>{s.login}</Text>
                                  {s.display_name && (
                                    <Text size="xs" c="dimmed">{s.display_name}</Text>
                                  )}
                                </Table.Td>
                                <Table.Td>
                                  <Group gap={4}>
                                    {s.categories.map((cat) => (
                                      <Badge key={cat} size="xs" variant="outline">
                                        {cat}
                                      </Badge>
                                    ))}
                                  </Group>
                                </Table.Td>
                                <Table.Td ta="right" fw={700}>
                                  {Math.round(s.risk_score)}
                                </Table.Td>
                                <Table.Td ta="right">
                                  <Text size="sm" fw={600}>{s.total_score}</Text>
                                  <Text size="xs" c="dimmed">{s.solved_count} OK</Text>
                                </Table.Td>
                              </Table.Tr>
                            );
                          })
                        )}
                      </Table.Tbody>
                    </Table>
                  </ScrollArea>
                </Card>

                <Card withBorder radius="md" p="md">
                  {!activeSuspect ? (
                    <Text c="dimmed" ta="center" py="xl">
                      Выберите участника слева для подробного разбора.
                    </Text>
                  ) : (
                    <Stack gap="sm">
                      <Group justify="space-between" align="flex-start" wrap="wrap">
                        <Stack gap={2}>
                          <Group gap="xs">
                            <Badge color={levelColor(activeSuspect.level)} variant="filled">
                              {levelLabel(activeSuspect.level)}
                            </Badge>
                            <Text fw={700}>{activeSuspect.login}</Text>
                            {activeSuspect.display_name && (
                              <Text size="sm" c="dimmed">({activeSuspect.display_name})</Text>
                            )}
                          </Group>
                          <Text size="xs" c="dimmed">
                            Баллы: {activeSuspect.total_score} · OK: {activeSuspect.solved_count} ·
                            Итоговый риск: {Math.round(activeSuspect.risk_score)}/100
                          </Text>
                        </Stack>

                        {activeSubmission && (
                          <Group gap="xs">
                            <Button
                              size="xs"
                              color="red"
                              variant="light"
                              leftSection={<IconBan size={14} />}
                              onClick={() => {
                                const prob = problemById.get(activeSubmission.problem_id);
                                setSanctionTarget({
                                  submissionId: activeSubmission.id,
                                  userId: activeSuspect.user_id,
                                  problemId: activeSubmission.problem_id,
                                  username: activeSuspect.login,
                                  problemTitle: prob ? `${prob.code}. ${prob.title}` : undefined,
                                });
                                setSanctionAction(
                                  activeSubmission.blocked ? "unblock_submission" : "block_submission",
                                );
                              }}
                            >
                              {activeSubmission.blocked ? "Разблокировать посылку" : "Обнулить посылку"}
                            </Button>
                            <Button
                              size="xs"
                              color="red"
                              leftSection={<IconBan size={14} />}
                              onClick={() => {
                                const prob = problemById.get(activeSubmission.problem_id);
                                setSanctionTarget({
                                  submissionId: activeSubmission.id,
                                  userId: activeSuspect.user_id,
                                  problemId: activeSubmission.problem_id,
                                  username: activeSuspect.login,
                                  problemTitle: prob ? `${prob.code}. ${prob.title}` : undefined,
                                });
                                setSanctionAction("block_problem");
                              }}
                            >
                              Обнулить задачу
                            </Button>
                          </Group>
                        )}
                      </Group>

                      <SimpleGrid cols={4} spacing="xs">
                        {[
                          {label: "Сходство / плагиат", val: activeSuspect.plagiarism_score, color: "red"},
                          {label: "ИИ-эталон", val: activeSuspect.ai_score, color: "violet"},
                          {label: "Перепечатка", val: activeSuspect.retyping_score, color: "orange"},
                          {label: "Аномалии", val: activeSuspect.anomaly_score, color: "blue"},
                        ].map((d) => (
                          <Stack key={d.label} gap={2}>
                            <Group justify="space-between">
                              <Text size="xs" c="dimmed">{d.label}</Text>
                              <Text size="xs" fw={600}>{Math.round(d.val)}</Text>
                            </Group>
                            <Progress value={d.val} color={d.color} size="xs" />
                          </Stack>
                        ))}
                      </SimpleGrid>

                      <Card withBorder p="xs" bg="var(--mantine-color-yellow-light)">
                        <Stack gap={4}>
                          {activeSuspect.reasons.map((r, idx) => (
                            <Text key={idx} size="xs">• {r}</Text>
                          ))}
                        </Stack>
                      </Card>

                      {suspectPairs.length > 0 && (
                        <Group gap="xs" wrap="wrap">
                          <Text size="xs" fw={600}>Сравнить рядом:</Text>
                          {suspectPairs.map(({pair, index}) => {
                            const prob = problemById.get(pair.problem_id);
                            let otherLabel = userLabel(pair.user1_id);
                            if (pair.is_reference_match) {
                              otherLabel =
                                pair.reference_kind === "author"
                                  ? `Эталон: ${pair.reference_label}`
                                  : `ИИ: ${pair.reference_label}`;
                            } else if (pair.user1_id === activeSuspect.user_id) {
                              otherLabel = userLabel(pair.user2_id);
                            }
                            return (
                              <Button
                                key={index}
                                size="compact-xs"
                                variant="light"
                                onClick={() => {
                                  setSelectedPairIdx(index);
                                  setActiveTab("pairs");
                                }}
                              >
                                {prob?.code ?? "?"} ↔ {otherLabel} ({Math.round(pair.similarity * 100)}%)
                              </Button>
                            );
                          })}
                        </Group>
                      )}

                      <Divider label="История посылок участника (включая CE)" labelPosition="left" />

                      <Group gap={6} wrap="wrap">
                        {suspectSubmissions.map((sub, idx) => {
                          const prob = problemById.get(sub.problem_id);
                          const hasEv = (activeSuspect.evidence_by_sub[sub.id]?.length ?? 0) > 0;
                          const isCur = activeSubmission?.id === sub.id;
                          let btnVariant: "filled" | "light" | "default" = "default";
                          let btnColor = "gray";
                          if (isCur) {
                            btnVariant = "filled";
                            btnColor = "blue";
                          } else if (hasEv) {
                            btnVariant = "light";
                            btnColor = "yellow";
                          }
                          return (
                            <Button
                              key={sub.id}
                              size="compact-xs"
                              variant={btnVariant}
                              color={btnColor}
                              onClick={() => setSelectedSubId(sub.id)}
                            >
                              {prob?.code ?? "?"}.{idx + 1} ({sub.verdict}, {sub.language})
                              {hasEv ? " ★" : ""}
                              {sub.blocked ? " ⊘" : ""}
                            </Button>
                          );
                        })}
                      </Group>

                      {activeSubmission && (
                        <Card withBorder p={0}>
                          <IntegrityCodeView
                            code={activeSubmission.code}
                            evidenceLines={activeSuspect.evidence_by_sub[activeSubmission.id]}
                            maxHeight={300}
                          />
                        </Card>
                      )}
                    </Stack>
                  )}
                </Card>
              </SimpleGrid>
            </Stack>
          )}
        </Tabs.Panel>

        <Tabs.Panel value="pairs" pt="md">
          {!report || report.pairs.length === 0 ? (
            <Card withBorder radius="md" p="xl">
              <Text ta="center" c="dimmed">
                Подозрительных пар и кластеров не найдено.
              </Text>
            </Card>
          ) : (
            <Stack gap="md">
              {report.clusters.length > 0 && (
                <Group gap="xs" wrap="wrap">
                  {report.clusters.map((cl) => {
                    const prob = problemById.get(cl.problem_id);
                    return (
                      <Badge
                        key={cl.cluster_id}
                        size="lg"
                        variant="light"
                        color={levelColor(cl.level)}
                      >
                        Кластер {cl.cluster_id} · Задача {prob?.code ?? "?"} · {cl.member_user_ids.length} чел.
                        {cl.reference_labels.length > 0
                          ? ` · ИИ: ${cl.reference_labels.join(", ")}`
                          : ""}
                      </Badge>
                    );
                  })}
                </Group>
              )}

              <Card withBorder radius="md" p={0}>
                <ScrollArea h={240}>
                  <Table striped highlightOnHover>
                    <Table.Thead>
                      <Table.Tr>
                        <Table.Th>Кластер</Table.Th>
                        <Table.Th>Уровень</Table.Th>
                        <Table.Th>Задача</Table.Th>
                        <Table.Th>Схожесть AST</Table.Th>
                        <Table.Th>Участник 1</Table.Th>
                        <Table.Th>Участник 2 / Эталон</Table.Th>
                        <Table.Th>Общие имена</Table.Th>
                      </Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {report.pairs.map((p, idx) => {
                        const prob = problemById.get(p.problem_id);
                        const isSel = selectedPairIdx === idx;
                        return (
                          <Table.Tr
                            key={`${p.sub1_id}-${p.sub2_id}-${idx}`}
                            style={{
                              cursor: "pointer",
                              background: isSel ? "var(--mantine-color-blue-light)" : undefined,
                            }}
                            onClick={() => setSelectedPairIdx(idx)}
                          >
                            <Table.Td>{p.cluster_id ?? "—"}</Table.Td>
                            <Table.Td>
                              <Badge color={levelColor(p.level)} variant="light" size="sm">
                                {levelLabel(p.level)}
                              </Badge>
                            </Table.Td>
                            <Table.Td fw={600}>{prob?.code ?? p.problem_id}</Table.Td>
                            <Table.Td fw={700}>{Math.round(p.similarity * 100)}%</Table.Td>
                            <Table.Td>{userLabel(p.user1_id)}</Table.Td>
                            <Table.Td>
                              {p.is_reference_match ? (
                                <Badge color={p.reference_kind === "author" ? "blue" : "violet"} variant="light">
                                  {p.reference_kind === "author" ? "Эталон" : "ИИ"}: {p.reference_label}
                                </Badge>
                              ) : (
                                userLabel(p.user2_id)
                              )}
                            </Table.Td>
                            <Table.Td>{p.shared_ids.slice(0, 6).join(", ")}</Table.Td>
                          </Table.Tr>
                        );
                      })}
                    </Table.Tbody>
                  </Table>
                </ScrollArea>
              </Card>

              {activePair && (
                <Card withBorder radius="md" p="md">
                  <Stack gap="sm">
                    <Group justify="space-between" wrap="wrap">
                      <Group gap="xs">
                        <Badge color={levelColor(activePair.level)} variant="filled">
                          {levelLabel(activePair.level)}
                        </Badge>
                        <Text fw={700}>
                          Задача {problemById.get(activePair.problem_id)?.code ?? "?"} · Схожесть{" "}
                          {Math.round(activePair.similarity * 100)}% (покрытие{" "}
                          {Math.round(activePair.containment * 100)}%)
                        </Text>
                      </Group>
                    </Group>

                    <Stack gap={2}>
                      {activePair.reasons.map((r, i) => (
                        <Text key={i} size="xs" c="dimmed">• {r}</Text>
                      ))}
                    </Stack>

                    <SimpleGrid cols={{base: 1, lg: 2}} spacing="md">
                      <Card withBorder p={0}>
                        <BoxHeader
                          title={`Участник 1: ${userLabel(activePair.user1_id)}`}
                          sub={submissionsMap[activePair.sub1_id]}
                        />
                        <IntegrityCodeView
                          code={submissionsMap[activePair.sub1_id]?.code ?? ""}
                          matchedRanges={activePair.left_ranges}
                          maxHeight={420}
                        />
                      </Card>
                      <Card withBorder p={0}>
                        <BoxHeader
                          title={
                            activePair.is_reference_match
                              ? `${activePair.reference_kind === "author" ? "Авторский эталон" : "ИИ-эталон"}: ${activePair.reference_label}`
                              : `Участник 2: ${userLabel(activePair.user2_id)}`
                          }
                          sub={submissionsMap[activePair.sub2_id]}
                        />
                        <IntegrityCodeView
                          code={
                            activePair.is_reference_match && activePair.reference_id
                              ? (referencesMap[activePair.reference_id]?.code ?? "")
                              : (submissionsMap[activePair.sub2_id]?.code ?? "")
                          }
                          matchedRanges={activePair.right_ranges}
                          maxHeight={420}
                        />
                      </Card>
                    </SimpleGrid>
                  </Stack>
                </Card>
              )}
            </Stack>
          )}
        </Tabs.Panel>

        <Tabs.Panel value="references" pt="md">
          <IntegrityReferencesTab
            contestId={contestId}
            problems={problems}
            references={referencesQuery.data?.references ?? []}
          />
        </Tabs.Panel>
      </Tabs>

      <SubmissionSanctionsModal
        actionType={sanctionAction}
        onClose={() => setSanctionAction(null)}
        contestId={contestId}
        submissionId={sanctionTarget.submissionId}
        userId={sanctionTarget.userId}
        problemId={sanctionTarget.problemId}
        username={sanctionTarget.username}
        problemTitle={sanctionTarget.problemTitle}
        onSuccess={() => {
          void refreshRun();
        }}
      />
    </Stack>
  );
};

type BoxHeaderProps = {
  title: string;
  sub?: IntegritySubmission;
};

const BoxHeader = ({title, sub}: BoxHeaderProps): ReactNode => {
  return (
    <Group
      justify="space-between"
      px="sm"
      py="xs"
      style={{borderBottom: "1px solid var(--mantine-color-default-border)"}}
    >
      <Text size="xs" fw={700}>{title}</Text>
      {sub && (
        <Text size="xs" c="dimmed">
          {sub.verdict} · {sub.language} · {formatDateTime(sub.submitted_at)}
        </Text>
      )}
    </Group>
  );
};

export default IntegrityPage;
