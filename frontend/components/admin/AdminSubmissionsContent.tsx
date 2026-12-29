import {ActionIcon, Badge, Box, Button, Center, Container, Group, Select, Skeleton, Stack, Table, Text, TextInput, Title, Tooltip} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconRefresh, IconSearch, IconX} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useEffect, useState} from "react";
import {useLocation, useNavigate, useSearchParams, Link} from "react-router-dom";

import classes from "@/components/shared/DataTable.module.css";
import {SubmissionDetailsModal} from '@/components/submissions';
import {http, unwrap} from "@/lib/api";
import {languageName, useLanguages} from "@/lib/languages";
import {ShortVerdictString, StateColor, StateString, SubmissionState, TimeBeautify} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import type {SubmissionModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type AdminSubmissionsContentProps = {
  cursor?: string;
  state?: string;
  language?: string;
  contestId?: string;
  problemId?: string;
  userId?: string;
};

export const AdminSubmissionsContent = ({
  cursor,
  state,
  language,
  contestId,
  problemId,
  userId,
}: AdminSubmissionsContentProps): ReactNode => {
  const catalog = useLanguages();
  const navigate = useNavigate();
  const {pathname} = useLocation();
  const [searchParams] = useSearchParams();
  const [rejudgingId, setRejudgingId] = useState<string | null>(null);
  const [selectedSubmissionId, setSelectedSubmissionId] = useState<string | null>(null);

  const parsedState = state !== undefined && state !== "" ? Number(state) : undefined;
  const stateFilter = parsedState !== undefined && Number.isInteger(parsedState) ? parsedState : undefined;

  const [selectedState, setSelectedState] = useState<string>(stateFilter !== undefined ? String(stateFilter) : "all");
  const [selectedLanguage, setSelectedLanguage] = useState<string>(language || "all");
  const [contestFilter, setContestFilter] = useState<string>(contestId || "");
  const [problemFilter, setProblemFilter] = useState<string>(problemId || "");
  const [userFilter, setUserFilter] = useState<string>(userId || "");

  useEffect(() => {
    setSelectedState(stateFilter !== undefined ? String(stateFilter) : "all");
  }, [stateFilter]);

  useEffect(() => {
    setSelectedLanguage(language || "all");
  }, [language]);

  useEffect(() => {
    setContestFilter(contestId || "");
  }, [contestId]);

  useEffect(() => {
    setProblemFilter(problemId || "");
  }, [problemId]);

  useEffect(() => {
    setUserFilter(userId || "");
  }, [userId]);

  const updateFilters = (updates: Record<string, string | undefined>) => {
    const params = new URLSearchParams(searchParams.toString());
    params.delete("cursor");

    Object.entries(updates).forEach(([key, val]) => {
      if (!val || val === "all") {
        params.delete(key);
      } else {
        params.set(key, val);
      }
    });

    navigate(`${pathname}?${params.toString()}`);
  };

  const handleClearFilters = () => {
    setSelectedState("all");
    setSelectedLanguage("all");
    setContestFilter("");
    setProblemFilter("");
    setUserFilter("");
    navigate(pathname);
  };

  const {data, error, isLoading, refetch: mutate} = useQuery({
    queryKey: ["admin-submissions", cursor, stateFilter, language, contestId, problemId, userId],
    queryFn: () =>
      unwrap(
        http.GET("/submissions", {
          params: {
            query: {
              cursor: cursor || undefined,
              pageSize: 10,
              contestId: contestId || undefined,
              problemId: problemId || undefined,
              userId: userId || undefined,
              state: stateFilter,
              language: language || undefined,
            },
          },
        }),
      ),
  });

  const submissions = (data?.submissions || []) as unknown as SubmissionModel[];
  const nextCursor = data?.next_cursor;

  const handleRejudge = async (e: React.MouseEvent, submission: SubmissionModel) => {
    e.stopPropagation();
    if (!submission.contest_id) {
      return;
    }
    setRejudgingId(submission.id);
    try {
      const {error: err} = await http.POST("/contests/{contest_id}/rejudge", {
        params: {path: {contest_id: submission.contest_id}},
        body: {submission_id: submission.id},
      });

      if (err) {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(err, "Не удалось перепроверить посылку"),
          color: "red",
        });
        return;
      }

      notifications.show({
        title: "Успех",
        message: "Посылка отправлена на перепроверку",
        color: "green",
      });

      mutate();
    } finally {
      setRejudgingId(null);
    }
  };

  if (error) {
    return (
      <Container size="xl" pb="md">
        <Center>
          <Stack align="center">
            <Title order={2}>Ошибка при загрузке посылок</Title>
            <Text c="dimmed">{error.message}</Text>
          </Stack>
        </Center>
      </Container>
    );
  }

  const hasActiveFilters = !!(state || language || contestId || problemId || userId);

  const buildUrl = (next?: string): string => {
    const params = new URLSearchParams();
    if (next) {
      params.set("cursor", next);
    }
    if (state) {
      params.set("state", state);
    }
    if (language) {
      params.set("language", language);
    }
    if (contestId) {
      params.set("contestId", contestId);
    }
    if (problemId) {
      params.set("problemId", problemId);
    }
    if (userId) {
      params.set("userId", userId);
    }
    const qs = params.toString();
    return qs ? `${pathname}?${qs}` : pathname;
  };

  return (
    <Container size="xl" pb="md">
      <Stack gap="md">
        <Group wrap="wrap" align="flex-end" gap="sm">
          <Select
            label="Вердикт"
            size="xs"
            value={selectedState}
            onChange={(val) => {
              const v = val || "all";
              setSelectedState(v);
              updateFilters({state: v});
            }}
            data={[
              {value: "all", label: "Все вердикты"},
              {value: String(SubmissionState.ACCEPTED), label: "AC (Принято)"},
              {value: String(SubmissionState.WRONG_ANSWER), label: "WA (Неверный ответ)"},
              {value: String(SubmissionState.TIME_LIMIT), label: "TLE (Превышение времени)"},
              {value: String(SubmissionState.MEMORY_LIMIT), label: "MLE (Превышение памяти)"},
              {value: String(SubmissionState.COMPILATION_ERROR), label: "CE (Ошибка компиляции)"},
              {value: String(SubmissionState.RUNTIME_ERROR), label: "RE (Ошибка выполнения)"},
              {value: String(SubmissionState.PRESENTATION_ERROR), label: "PE (Ошибка форматирования)"},
              {value: String(SubmissionState.OUTPUT_LIMIT), label: "OLE (Превышен лимит вывода)"},
              {value: String(SubmissionState.IDLENESS_LIMIT), label: "ILE (Превышено время ожидания)"},
              {value: String(SubmissionState.PARTIAL), label: "PT (Частичное решение)"},
              {value: String(SubmissionState.INTERNAL_ERROR), label: "IE (Ошибка системы)"},
              {value: String(SubmissionState.TESTING), label: "Тестируется"},
              {value: String(SubmissionState.DISQUALIFIED), label: "DQ (Дисквалифицировано)"},
            ]}
            style={{width: 170}}
          />

          <Select
            label="Язык"
            size="xs"
            value={selectedLanguage}
            onChange={(val) => {
              const v = val || "all";
              setSelectedLanguage(v);
              updateFilters({language: v});
            }}
            data={[
              {value: "all", label: "Все языки"},
              ...catalog.map((option) => ({value: option.id, label: option.name})),
            ]}
            style={{width: 200}}
          />

          <TextInput
            label="ID контеста"
            size="xs"
            placeholder="Фильтр по контесту..."
            value={contestFilter}
            onChange={(e) => setContestFilter(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                updateFilters({contestId: contestFilter});
              }
            }}
            style={{width: 160}}
          />

          <TextInput
            label="ID задачи"
            size="xs"
            placeholder="Фильтр по задаче..."
            value={problemFilter}
            onChange={(e) => setProblemFilter(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                updateFilters({problemId: problemFilter});
              }
            }}
            style={{width: 160}}
          />

          <TextInput
            label="ID пользователя"
            size="xs"
            placeholder="Фильтр по автору..."
            value={userFilter}
            onChange={(e) => setUserFilter(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                updateFilters({userId: userFilter});
              }
            }}
            style={{width: 160}}
          />

          <ActionIcon
            variant="light"
            color="blue"
            size="sm"
            title="Применить текстовые фильтры"
            onClick={() =>
              updateFilters({
                contestId: contestFilter,
                problemId: problemFilter,
                userId: userFilter,
              })
            }
          >
            <IconSearch size={14} />
          </ActionIcon>

          {hasActiveFilters && (
            <ActionIcon
              variant="subtle"
              color="red"
              size="sm"
              title="Сбросить все фильтры"
              onClick={handleClearFilters}
            >
              <IconX size={14} />
            </ActionIcon>
          )}
        </Group>

        {isLoading && (
          <Stack gap="sm">
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
          </Stack>
        )}
        {!isLoading && submissions.length === 0 && (
          <Center py="xl">
            <Text c="dimmed">Посылки не найдены</Text>
          </Center>
        )}
        {!isLoading && submissions.length > 0 && (
          <>
            <Box className={classes.tableContainer}>
              <Table className={classes.table} verticalSpacing="xs">
                <Table.Thead className={classes.thead}>
                  <Table.Tr>
                    <Table.Th style={{width: "12%"}}>ID</Table.Th>
                    <Table.Th style={{width: "20%"}}>Задача</Table.Th>
                    <Table.Th style={{width: "15%"}}>Контест</Table.Th>
                    <Table.Th style={{width: "15%"}}>Отправитель</Table.Th>
                    <Table.Th style={{width: "10%"}}>Язык</Table.Th>
                    <Table.Th style={{width: "13%"}}>Вердикт</Table.Th>
                    <Table.Th style={{width: "10%"}}>Когда</Table.Th>
                    <Table.Th style={{width: "5%"}}>Действия</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody className={classes.tbody}>
                  {submissions.map((submission: SubmissionModel) => (
                    <Table.Tr key={submission.id}>
                      <Table.Td>
                        <Text
                          c="blue"
                          fw={500}
                          style={{cursor: "pointer"}}
                          onClick={() => setSelectedSubmissionId(submission.id)}
                        >
                          {submission.id.slice(0, 8)}...
                        </Text>
                      </Table.Td>
                      <Table.Td>
                        <Link
                          to={
                            submission.organization_login
                              ? `/${submission.organization_login}/problems/${submission.problem_id}`
                              : `/problems/${submission.problem_id}`
                          }
                          style={{textDecoration: "none"}}
                        >
                          <Text c="blue" lineClamp={1}>
                            {submission.problem_title || submission.problem_id.slice(0, 8)}
                          </Text>
                        </Link>
                      </Table.Td>
                      <Table.Td>
                        {submission.contest_login ? (
                          <Link
                            to={
                              submission.organization_login
                                ? `/${submission.organization_login}/${submission.contest_login}`
                                : `/${submission.contest_login}`
                            }
                            style={{textDecoration: "none"}}
                          >
                            <Text c="blue" lineClamp={1}>
                              {submission.contest_title || submission.contest_login}
                            </Text>
                          </Link>
                        ) : (
                          <Text c="dimmed">—</Text>
                        )}
                      </Table.Td>
                      <Table.Td>
                        <Link to={`/@${submission.username}`} style={{textDecoration: "none"}}>
                          <Text c="blue" lineClamp={1}>
                            {submission.username}
                          </Text>
                        </Link>
                      </Table.Td>
                      <Table.Td>
                        <Badge variant="light" color="gray" tt="none">
                          {languageName(catalog, submission.language)}
                        </Badge>
                      </Table.Td>
                      <Table.Td>
                        <Tooltip
                          label={StateString(submission.state, submission.failed_test, submission.pretests)}
                          withArrow
                        >
                          <Text
                            c={StateColor(submission.state)}
                            fw={600}
                            style={{cursor: "pointer"}}
                            onClick={() => setSelectedSubmissionId(submission.id)}
                          >
                            {submission.result_hidden ? "Скрыто" : ShortVerdictString(submission.state, submission.failed_test, submission.pretests)}
                          </Text>
                        </Tooltip>
                      </Table.Td>
                      <Table.Td>
                        <Text className={classes.dateCell}>
                          {TimeBeautify(submission.created_at)}
                        </Text>
                      </Table.Td>
                      <Table.Td onClick={(e) => e.stopPropagation()}>
                        <Tooltip label="Перепроверить посылку">
                          <ActionIcon
                            variant="subtle"
                            color="orange"
                            loading={rejudgingId === submission.id}
                            onClick={(e) => handleRejudge(e, submission)}
                          >
                            <IconRefresh size={16} />
                          </ActionIcon>
                        </Tooltip>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Box>

            {(cursor || nextCursor) && (
              <Group justify="center" gap="xs">
                {cursor && (
                  <>
                    <Button size="sm" variant="default" component={Link} to={buildUrl()}>
                      В начало
                    </Button>
                    <Button size="sm" variant="default" onClick={() => navigate(-1)}>
                      Назад
                    </Button>
                  </>
                )}
                {nextCursor && (
                  <Button size="sm" variant="default" component={Link} to={buildUrl(nextCursor)}>
                    Далее
                  </Button>
                )}
              </Group>
            )}
          </>
        )}
      </Stack>

      <SubmissionDetailsModal
        submissionId={selectedSubmissionId}
        opened={Boolean(selectedSubmissionId)}
        onClose={() => setSelectedSubmissionId(null)}
      />
    </Container>
  );
};
