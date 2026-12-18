import {ActionIcon, Autocomplete, Badge, Button, Center, Divider, Group, Loader, Modal, NumberInput, Select, Stack, Switch, Table, Text, Tooltip} from "@mantine/core";
import {useDebouncedValue} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconDeviceFloppy, IconGripVertical, IconPlus, IconRefresh, IconRotate2, IconTrash} from "@tabler/icons-react";
import {useInfiniteQuery, useQueryClient} from "@tanstack/react-query";
import {useEffect, useState} from "react";
import {useRevalidator} from "react-router-dom";

import {DownloadStatementsButton} from "@/components/contests/DownloadStatementsButton";
import tableClasses from "@/components/shared/DataTable.module.css";
import {StatusMessage} from "@/components/shared/StatusMessage";
import {api, unwrap} from "@/lib/api";
import {numberToLetters} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import classes from "./ProblemsSection.module.css";

import type * as corev1 from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

interface ProblemsSectionProps {
  orgLogin: string;
  contestLogin: string;
  contestId: string;
  initialProblems: Array<corev1.ContestProblemListItemModel>;
  ranking: corev1.ContestRanking;
}

interface PointsCellProps {
  contestId: string;
  problem: corev1.ContestProblemListItemModel;
  field: "points" | "bonus";
  onSaved: () => void;
}

const PointsCell = ({contestId, problem, field, onSaved}: PointsCellProps): ReactNode => {
  const current = field === "points" ? problem.max_score : problem.bonus;
  const [value, setValue] = useState<string | number>(current);
  useEffect(() => setValue(current), [current]);
  if ((field === "points" && problem.grading === "points") || !problem.permissions.manage) {
    return <Text size="sm">{current}</Text>;
  }
  const save = async () => {
    if (value === "" || Number(value) === current) {
      setValue(current);
      return;
    }
    const {error} = await api.PATCH("/contests/{contest_id}/problems/{problem_id}", {
      params: {path: {contest_id: contestId, problem_id: problem.problem_id}},
      body: {[field]: Number(value)},
    });
    if (error) {
      notifications.show({title: "Ошибка", message: problemMessage(error, "Не удалось сохранить баллы"), color: "red"});
      setValue(current);
      return;
    }
    onSaved();
  };
  return (
    <NumberInput size="xs" w={90} min={0} decimalScale={2} aria-label={`${field === "points" ? "Баллы" : "Бонус"} за ${problem.title}`}
      value={value} onChange={setValue} onBlur={() => void save()} />
  );
};

const checkHasChanges = (
  current: corev1.ContestProblemListItemModel[],
  saved: corev1.ContestProblemListItemModel[],
): boolean => {
  if (current.length !== saved.length) {
    return true;
  }
  for (let i = 0; i < current.length; i++) {
    if (
      current[i].problem_id !== saved[i].problem_id ||
      current[i].position !== saved[i].position
    ) {
      return true;
    }
  }
  return false;
};

export const ProblemsSection = ({
  orgLogin,
  contestLogin,
  contestId,
  initialProblems,
  ranking,
}: ProblemsSectionProps): ReactNode => {
  const revalidator = useRevalidator();
  const queryClient = useQueryClient();
  const bookletsKey = api.queryOptions("get", "/contests/{contest_id}/booklets", {params: {path: {contest_id: contestId}}}).queryKey;
  const contestQueryKey = api.queryOptions("get", "/organizations/{org_login}/contests/{contest_login}", {
    params: {path: {org_login: orgLogin, contest_login: contestLogin}},
  }).queryKey;
  const refreshSettings = () => {
    void queryClient.invalidateQueries({queryKey: contestQueryKey});
    void revalidator.revalidate();
  };
  const toggleProblem = async (problem: corev1.ContestProblemListItemModel) => {
    const {error} = await api.PATCH("/contests/{contest_id}/problems/{problem_id}", {
      params: {path: {contest_id: contestId, problem_id: problem.problem_id}},
      body: {disabled: !problem.disabled},
    });
    if (error) {
      notifications.show({title: "Ошибка", message: problemMessage(error, "Не удалось изменить приём посылок"), color: "red"});
      return;
    }
    refreshSettings();
  };
  const [problems, setProblems] = useState(initialProblems);
  const [savedProblems, setSavedProblems] = useState(initialProblems);
  const [hasUnsavedChanges, setHasUnsavedChanges] = useState(false);
  const [savingOrder, setSavingOrder] = useState(false);

  const [draggedIndex, setDraggedIndex] = useState<number | null>(null);
  const [dragOverIndex, setDragOverIndex] = useState<number | null>(null);

  const [searchQuery, setSearchQuery] = useState("");
  const [debouncedQuery] = useDebouncedValue(searchQuery, 300);
  const [searchResults, setSearchResults] = useState<corev1.ProblemsListItemModel[]>([]);
  const [searching, setSearching] = useState(false);
  const [selectedProblemId, setSelectedProblemId] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const [replaceTarget, setReplaceTarget] = useState<{ problemId: string; title: string } | null>(null);
  const [selectedPackageId, setSelectedPackageId] = useState<string | null>(null);
  const [replacing, setReplacing] = useState(false);

  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  useEffect(() => {
    setProblems(initialProblems);
    setSavedProblems(initialProblems);
    setHasUnsavedChanges(false);
  }, [initialProblems]);

  useEffect(() => {
    const searchProblemsAsync = async () => {
      if (!debouncedQuery || debouncedQuery.length < 2) {
        setSearchResults([]);
        return;
      }

      setSearching(true);
      const {data: response, error} = await api.GET("/problems", {
        params: {
          query: {
            page: 1,
            pageSize: 10,
            search: debouncedQuery,
          },
        },
      });
      setSearching(false);

      if (error) {
        console.error("Failed to search problems:", error);
        return;
      }

      setSearchResults(response?.problems || []);
    };

    searchProblemsAsync();
  }, [debouncedQuery]);

  const handleAddProblem = async () => {
    if (!selectedProblemId) {
      return;
    }

    setAdding(true);
    const {error} = await api.POST(
      "/contests/{contest_id}/problems",
      {
        params: {
          path: {contest_id: contestId},
          query: {problem_id: selectedProblemId},
        },
      },
    );
    setAdding(false);

    if (error) {
      console.error("Failed to add problem:", error);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось добавить задачу"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось добавить задачу",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Задача добавлена в контест",
    });

    setSearchQuery("");
    setSelectedProblemId(null);
    void queryClient.invalidateQueries({queryKey: contestQueryKey});
    void queryClient.invalidateQueries({queryKey: bookletsKey});
    void revalidator.revalidate();
  };

  const handleDeleteProblem = async (problemId: string) => {
    setDeletingId(problemId);
    const {error} = await api.DELETE(
      "/contests/{contest_id}/problems/{problem_id}",
      {
        params: {path: {contest_id: contestId, problem_id: problemId}},
      },
    );
    setDeletingId(null);

    if (error) {
      console.error("Failed to delete problem:", error);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось удалить задачу"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось удалить задачу",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Задача удалена из контеста",
    });

    void queryClient.invalidateQueries({queryKey: contestQueryKey});
    void queryClient.invalidateQueries({queryKey: bookletsKey});
    void revalidator.revalidate();
  };

  const handleDragStart = (e: React.DragEvent, index: number) => {
    e.dataTransfer.setData("text/plain", `${index}`);
    e.dataTransfer.effectAllowed = "move";
    setDraggedIndex(index);
  };

  const handleDragOver = (e: React.DragEvent, index: number) => {
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    if (dragOverIndex !== index) {
      setDragOverIndex(index);
    }
  };

  const handleDragEnd = () => {
    setDraggedIndex(null);
    setDragOverIndex(null);
  };

  const handleDrop = (e: React.DragEvent, targetIndex: number) => {
    e.preventDefault();
    if (draggedIndex === null || draggedIndex === targetIndex) {
      setDraggedIndex(null);
      setDragOverIndex(null);
      return;
    }

    const updated = [...problems];
    const [moved] = updated.splice(draggedIndex, 1);
    updated.splice(targetIndex, 0, moved);

    const reindexed = updated.map((item, idx) => ({
      ...item,
      position: idx + 1,
    }));

    setProblems(reindexed);
    setHasUnsavedChanges(checkHasChanges(reindexed, savedProblems));
    setDraggedIndex(null);
    setDragOverIndex(null);
  };

  const handleRecalculatePositions = () => {
    const reindexed = problems.map((item, idx) => ({
      ...item,
      position: idx + 1,
    }));
    setProblems(reindexed);
    const changed = checkHasChanges(reindexed, savedProblems);
    setHasUnsavedChanges(changed);

    if (changed) {
      notifications.show({
        title: "Позиции пересчитаны",
        message: `Позиции перенумерованы (1..${reindexed.length}). Не забудьте сохранить порядок.`,
        color: "blue",
      });
    } else {
      notifications.show({
        title: "Позиции в порядке",
        message: "Все позиции уже идут последовательно без пропусков.",
        color: "gray",
      });
    }
  };

  const handleSaveOrder = async () => {
    setSavingOrder(true);
    const {error} = await api.PUT(
      "/contests/{contest_id}/problems/reorder",
      {
        params: {path: {contest_id: contestId}},
        body: {
          problems: problems.map((p) => ({
            problem_id: p.problem_id,
            position: p.position,
          })),
        },
      },
    );
    setSavingOrder(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось сохранить порядок задач"),
        color: "red",
      });
      return;
    }

    setSavedProblems(problems);
    setHasUnsavedChanges(false);
    notifications.show({
      title: "Успешно",
      message: "Порядок задач сохранён",
      color: "green",
    });
    void queryClient.invalidateQueries({queryKey: contestQueryKey});
    void queryClient.invalidateQueries({queryKey: bookletsKey});
    void revalidator.revalidate();
  };

  const handleResetOrder = () => {
    setProblems(savedProblems);
    setHasUnsavedChanges(false);
  };

  const packageHistory = useInfiniteQuery({
    queryKey: ["contest-package-history", replaceTarget?.problemId],
    enabled: !!replaceTarget,
    initialPageParam: 1,
    queryFn: ({pageParam}) => unwrap(api.GET("/problems/{id}/packages", {
      params: {path: {id: replaceTarget!.problemId}, query: {page: pageParam, pageSize: 50}},
    })),
    getNextPageParam: (last) => last.pagination.page < last.pagination.total_pages
      ? last.pagination.page + 1 : undefined,
  });
  const loadingPackages = !!replaceTarget && packageHistory.isPending;
  const availablePackages = [...new Map((packageHistory.data?.pages.flatMap((p) => p.packages) ?? [])
    .map((p) => [p.id, {value: p.id, label: `Ревизия ${p.revision} · ${p.package_hash.slice(0, 8)} (${new Date(p.created_at).toLocaleString("ru-RU")})`}])).values()];

  const effectivePackageId = selectedPackageId ?? availablePackages[0]?.value ?? null;

  const openReplacePackageModal = (problemId: string, title: string) => {
    setReplaceTarget({problemId, title});
    setSelectedPackageId(null);
  };

  const handleConfirmReplacePackage = async () => {
    if (!replaceTarget || !effectivePackageId) {
      return;
    }

    setReplacing(true);
    const {error} = await api.POST(
      "/contests/{contest_id}/problems",
      {
        params: {
          path: {contest_id: contestId},
          query: {
            problem_id: replaceTarget.problemId,
            package_id: effectivePackageId,
          },
        },
      },
    );
    setReplacing(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось обновить пакет задачи"),
        color: "red",
      });
      return;
    }

    notifications.show({
      title: "Успешно",
      message: "Пакет задачи обновлён на контесте",
      color: "green",
    });

    setReplaceTarget(null);
    void queryClient.invalidateQueries({queryKey: contestQueryKey});
    void queryClient.invalidateQueries({queryKey: bookletsKey});
    void revalidator.revalidate();
  };

  const autocompleteData = searchResults.map((p) => ({
    value: p.id,
    label: p.title,
  }));

  return (
    <>
      <Stack gap="md">
        <Stack gap="xs">
          <Text size="sm" fw={500}>
            Добавить задачу
          </Text>
          <Group gap="sm">
            <Autocomplete
              placeholder="Поиск среди ваших задач..."
              value={searchQuery}
              onChange={setSearchQuery}
              onOptionSubmit={(value) => {
                setSelectedProblemId(value);
                const selected = searchResults.find((p) => p.id === value);
                if (selected) {
                  setSearchQuery(selected.title);
                }
              }}
              data={autocompleteData}
              rightSection={searching && <Loader size="xs" />}
              style={{flex: 1}}
            />
            <Button
              onClick={handleAddProblem}
              disabled={!selectedProblemId || adding}
              loading={adding}
              leftSection={<IconPlus size={16} />}
            >
              Добавить
            </Button>
          </Group>
        </Stack>

        <Divider />

        <Group justify="space-between" align="center" wrap="wrap" gap="sm">
          <Text size="sm" fw={500}>
            Задачи контеста {problems.length > 0 && `(${problems.length})`}
          </Text>
          <Group gap="xs">
            <DownloadStatementsButton
              contestId={contestId}
              contestLogin={contestLogin}
              size="xs"
              variant="default"
            />
            <Button
              variant="default"
              size="xs"
              leftSection={<IconRefresh size={14} />}
              onClick={handleRecalculatePositions}
              disabled={problems.length === 0 || !problems.every((problem) => problem.permissions.manage)}
            >
              Пересчитать позиции
            </Button>
            {hasUnsavedChanges && (
              <>
                <Button
                  variant="subtle"
                  color="gray"
                  size="xs"
                  leftSection={<IconRotate2 size={14} />}
                  onClick={handleResetOrder}
                  disabled={savingOrder}
                >
                  Сбросить
                </Button>
                <Button
                  color="blue"
                  size="xs"
                  leftSection={<IconDeviceFloppy size={14} />}
                  onClick={handleSaveOrder}
                  loading={savingOrder}
                >
                  Сохранить порядок
                </Button>
              </>
            )}
          </Group>
        </Group>

        {problems.length === 0 ? (
          <Center py="xl">
            <Stack align="center" gap="sm">
              <Text size="lg" c="dimmed">
                Нет задач в контесте
              </Text>
              <Text size="sm" c="dimmed">
                Добавьте задачи из вашего списка
              </Text>
            </Stack>
          </Center>
        ) : (
          <div className={tableClasses.tableContainer}>
            <Table className={tableClasses.table}>
              <Table.Thead className={tableClasses.thead}>
                <Table.Tr>
                  <Table.Th style={{width: 36}} />
                  <Table.Th style={{width: 60}}>№</Table.Th>
                  <Table.Th>Название</Table.Th>
                  <Table.Th style={{width: 120}}>Время</Table.Th>
                  <Table.Th style={{width: 120}}>Память</Table.Th>
                  {ranking === "points" && (
                    <Table.Th style={{width: 110}}>
                      <Tooltip label="Задача по баллам стоит свой максимум; pass-fail — сколько указано" withArrow>
                        <span>Баллы</span>
                      </Tooltip>
                    </Table.Th>
                  )}
                  {ranking === "points" && <Table.Th>Бонус за AC</Table.Th>}
                  <Table.Th>Приём посылок</Table.Th>
                  <Table.Th style={{width: 130}}>Действия</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody className={tableClasses.tbody}>
                {problems.map((problem, index) => (
                  <Table.Tr
                    key={problem.problem_id}
                    draggable={problem.permissions.manage}
                    onDragStart={(e) => handleDragStart(e, index)}
                    onDragOver={(e) => handleDragOver(e, index)}
                    onDragEnd={handleDragEnd}
                    onDrop={(e) => handleDrop(e, index)}
                    className={`
                      ${draggedIndex === index ? classes.rowDragging : ""}
                      ${dragOverIndex === index && draggedIndex !== index ? classes.rowDragOver : ""}
                    `}
                  >
                    <Table.Td style={{width: 36, paddingLeft: 8, paddingRight: 4}}>
                      <Tooltip label="Перетащите для изменения порядка" withArrow>
                        <div className={classes.dragHandle}>
                          <IconGripVertical size={16} />
                        </div>
                      </Tooltip>
                    </Table.Td>
                    <Table.Td>
                      <Badge variant="light" color="blue">
                        {numberToLetters(problem.position)}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm" fw={500}>
                        {problem.title}
                      </Text>
                      <Text size="xs" c="dimmed">
                        {problem.problem_id?.toString().slice(0, 8)}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{problem.time_limit}ms</Text>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{problem.memory_limit}MB</Text>
                    </Table.Td>
                    {ranking === "points" && (["points", "bonus"] as const).map((field) => (
                      <Table.Td key={field}>
                        <PointsCell field={field} contestId={contestId} problem={problem} onSaved={refreshSettings} />
                      </Table.Td>
                    ))}
                    <Table.Td>
                      <Switch checked={!problem.disabled} disabled={!problem.permissions.manage}
                        aria-label={`Приём посылок по задаче ${problem.title}`}
                        onChange={() => void toggleProblem(problem)} />
                    </Table.Td>
                    <Table.Td>
                      <Group gap="xs" wrap="nowrap">
                        <Tooltip label="Заменить пакет" withArrow>
                          <ActionIcon
                            aria-label={`Заменить пакет ${problem.title}`}
                            disabled={!problem.permissions.manage}
                            color="blue"
                            variant="subtle"
                            onClick={() =>
                              openReplacePackageModal(
                                problem.problem_id,
                                problem.title,
                              )
                            }
                          >
                            <IconRefresh size={16} />
                          </ActionIcon>
                        </Tooltip>
                        <Tooltip label="Удалить задачу" withArrow>
                          <ActionIcon
                            color="red"
                            variant="subtle"
                            disabled={!problem.permissions.manage}
                            onClick={() => handleDeleteProblem(problem.problem_id)}
                            loading={deletingId === problem.problem_id}
                          >
                            <IconTrash size={16} />
                          </ActionIcon>
                        </Tooltip>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </div>
        )}
      </Stack>

      <Modal
        opened={!!replaceTarget}
        onClose={() => setReplaceTarget(null)}
        title={`Заменить пакет — ${replaceTarget?.title ?? ""}`}
        centered
        size="sm"
      >
        <Stack gap="md">
          {loadingPackages && (
            <Center py="md">
              <Loader size="sm" />
            </Center>
          )}
          {packageHistory.error && <Text c="red">Не удалось загрузить пакеты задачи: {packageHistory.error.message}</Text>}
          {!loadingPackages && !packageHistory.error && availablePackages.length === 0 && (
            <Text size="sm" c="dimmed">
              Среди загруженных версий нет готовых пакетов.
            </Text>
          )}
          {!loadingPackages && availablePackages.length > 0 && (
            <>
              <Select
                label="Выберите версию пакета"
                data={availablePackages}
                value={effectivePackageId}
                onChange={setSelectedPackageId}
              />
              <Button
                loading={replacing}
                onClick={handleConfirmReplacePackage}
                disabled={!effectivePackageId}
              >
                Обновить пакет на контесте
              </Button>
            </>
          )}
          {(packageHistory.hasNextPage || packageHistory.error) && (
            <Button variant="light" loading={packageHistory.isFetchingNextPage || packageHistory.isFetching}
              onClick={() => packageHistory.error && !packageHistory.data
                ? void packageHistory.refetch() : void packageHistory.fetchNextPage()}>
              {packageHistory.error ? "Повторить загрузку" : "Ещё"}
            </Button>
          )}
        </Stack>
      </Modal>

      <StatusMessage
        type={statusMessage?.type || "success"}
        message={statusMessage?.message || ""}
        opened={!!statusMessage}
        onClose={() => setStatusMessage(null)}
      />
    </>
  );
};
