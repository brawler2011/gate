import {ActionIcon, Autocomplete, Badge, Button, Center, Divider, Group, Loader, NumberInput, Popover, Select, Stack, Table, Text, Tooltip} from "@mantine/core";
import {useDebouncedValue} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconDeviceFloppy, IconFilter, IconGripVertical, IconPlus, IconRefresh, IconRotate2, IconTrash} from "@tabler/icons-react";
import {useQueryClient} from "@tanstack/react-query";
import {useEffect, useState} from "react";
import {useRevalidator} from "react-router-dom";

import {DownloadStatementsButton} from "@/components/contests/DownloadStatementsButton";
import {ReplaceProblemPackageModal, type ReplacePackageTarget} from "@/components/contests/ReplaceProblemPackageModal";
import {BankFilterChips, BankFilters, countActiveBankFilters, searchMode, useBankSearch} from "@/components/problems/BankFilters";
import tableClasses from "@/components/shared/DataTable.module.css";
import {StatusMessage} from "@/components/shared/StatusMessage";
import {api, http} from "@/lib/api";
import {emptyBankSelection, type BankSelection} from "@/lib/bankSearch";
import {numberToLetters} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import classes from "./ProblemsSection.module.css";

import type * as corev1 from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

const PROBLEM_STATUS_OPTIONS: Array<{value: corev1.ContestProblemStatus; label: string}> = [
  {value: "open", label: "Открыта"},
  {value: "closed", label: "Приём закрыт"},
  {value: "hidden", label: "Скрыта"},
];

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
    const {error} = await http.PATCH("/contests/{contest_id}/problems/{problem_id}", {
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
  const changeProblemStatus = async (
    problem: corev1.ContestProblemListItemModel,
    status: corev1.ContestProblemStatus,
  ) => {
    const {error} = await http.PATCH("/contests/{contest_id}/problems/{problem_id}", {
      params: {path: {contest_id: contestId, problem_id: problem.problem_id}},
      body: {status},
    });
    if (error) {
      notifications.show({title: "Ошибка", message: problemMessage(error, "Не удалось изменить статус задачи"), color: "red"});
      return;
    }
    if ((status === "hidden") !== (problem.status === "hidden")) {
      void queryClient.invalidateQueries({queryKey: bookletsKey});
    }
    refreshSettings();
  };
  const [problems, setProblems] = useState(initialProblems);
  const [savedProblems, setSavedProblems] = useState(initialProblems);
  const [hasUnsavedChanges, setHasUnsavedChanges] = useState(false);
  const [savingOrder, setSavingOrder] = useState(false);

  const [draggedIndex, setDraggedIndex] = useState<number | null>(null);
  const [dragOverIndex, setDragOverIndex] = useState<number | null>(null);

  const [filters, setFilters] = useState(emptyBankSelection);
  const [filtersOpened, setFiltersOpened] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [selectedProblemId, setSelectedProblemId] = useState<string | null>(null);
  const {params, error, suggestions, renderOption} = useBankSearch(selectedProblemId ? "" : searchQuery, filters);
  const [query] = useDebouncedValue(searchQuery, 250);
  const activeFilterCount = countActiveBankFilters(filters);
  const hasFilters = filters.tags.length || filters.exclude_tags.length ||
    filters.difficulty_min || filters.difficulty_max;
  const {data: matches, isFetching: searching, error: searchError} = api.useQuery("get", "/problems", {params: {query: {
    ...params, ready_only: true, exclude_contest_ids: [contestId], pageSize: 20,
  }}}, {enabled: !selectedProblemId && !error && query === searchQuery && Boolean(query.trim() || hasFilters)});
  const searchResults = matches?.problems ?? [];
  const autocompleteData = searchResults.map((p) => ({
    value: p.id, label: [p.title, p.difficulty, ...p.tags ?? []].filter(Boolean).join(" · "),
  }));
  const resetProblemSearch = () => {
    setSearchQuery("");
    setSelectedProblemId(null);
  };
  const handleFiltersChange = (value: BankSelection) => {
    setFilters(value);
    if (selectedProblemId) {
      resetProblemSearch();
    }
  };
  const handleResetFilters = () => {
    handleFiltersChange(emptyBankSelection);
  };
  const [adding, setAdding] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const [replaceTarget, setReplaceTarget] = useState<ReplacePackageTarget | null>(null);

  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  useEffect(() => {
    setProblems(initialProblems);
    setSavedProblems(initialProblems);
    setHasUnsavedChanges(false);
  }, [initialProblems]);

  const handleAddProblem = async () => {
    if (!selectedProblemId) {
      return;
    }

    setAdding(true);
    const {error} = await http.POST(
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

    resetProblemSearch();
    void queryClient.invalidateQueries({queryKey: contestQueryKey});
    void queryClient.invalidateQueries({queryKey: bookletsKey});
    void revalidator.revalidate();
  };

  const handleDeleteProblem = async (problemId: string) => {
    setDeletingId(problemId);
    const {error} = await http.DELETE(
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
    const {error} = await http.PUT(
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

  return (
    <>
      <Stack gap="md">
        <Stack gap="xs">
          <Text size="sm" fw={500}>
            Добавить задачу
          </Text>
          <Group gap="xs" align="flex-start" wrap="wrap">
            <Autocomplete
              aria-label="Поиск задачи"
              filter={({options}) => options}
              placeholder="Алгоритм, название или условие"
              error={error ?? (searchError ? problemMessage(searchError) : undefined)}
              value={searchQuery}
              onChange={setSearchQuery}
              onInput={() => setSelectedProblemId(null)}
              onOptionSubmit={(value) => {
                setSelectedProblemId(autocompleteData.some((p) => p.value === value) ? value : null);
              }}
              renderOption={renderOption}
              data={error ? suggestions : [...suggestions, ...autocompleteData]}
              rightSection={searching && <Loader size="xs" />}
              style={{flex: "1 1 260px", minWidth: 0}}
            />
            <Group gap="xs" wrap="nowrap">
              <Popover
                opened={filtersOpened}
                onChange={setFiltersOpened}
                position="bottom-end"
                width={360}
                shadow="sm"
                withinPortal
                styles={{dropdown: {maxWidth: "calc(100vw - 2rem)"}}}
              >
                <Popover.Target>
                  <Button
                    variant={activeFilterCount > 0 ? "light" : "default"}
                    leftSection={<IconFilter size={16} />}
                    onClick={() => setFiltersOpened((opened) => !opened)}
                    aria-expanded={filtersOpened}
                  >
                    Фильтры{activeFilterCount > 0 && ` · ${activeFilterCount}`}
                  </Button>
                </Popover.Target>
                <Popover.Dropdown>
                  <Stack gap="sm">
                    <Group justify="space-between" align="center">
                      <Text size="sm" fw={600}>Фильтры</Text>
                      <Button
                        size="xs"
                        variant="subtle"
                        color="gray"
                        disabled={activeFilterCount === 0}
                        onClick={handleResetFilters}
                      >
                        Сбросить
                      </Button>
                    </Group>
                    <BankFilters
                      value={filters}
                      onChange={handleFiltersChange}
                      comboboxWithinPortal={false}
                    />
                    <Text size="xs" c="dimmed">
                      Синтаксис в поиске: tag:graphs, -tag:dp, difficulty:1400..1800
                    </Text>
                  </Stack>
                </Popover.Dropdown>
              </Popover>
              <Button
                onClick={handleAddProblem}
                disabled={!selectedProblemId || adding}
                loading={adding}
                leftSection={<IconPlus size={16} />}
              >
                Добавить
              </Button>
            </Group>
          </Group>
          <BankFilterChips value={filters} onChange={handleFiltersChange} />
          {matches && params.search && !selectedProblemId && !error && (
            <Text size="sm" c="dimmed">{searchMode(Boolean(matches.semantic), params.semantic)}</Text>
          )}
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
                  <Table.Th style={{width: 165}}>Статус</Table.Th>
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
                      <Select
                        size="xs"
                        w={145}
                        allowDeselect={false}
                        data={PROBLEM_STATUS_OPTIONS}
                        value={problem.status}
                        disabled={!problem.permissions.manage}
                        aria-label={`Статус задачи ${problem.title}`}
                        onChange={(value) => {
                          if (value && value !== problem.status) {
                            void changeProblemStatus(problem, value as corev1.ContestProblemStatus);
                          }
                        }}
                      />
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
                              setReplaceTarget({
                                problemId: problem.problem_id,
                                title: problem.title,
                              })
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

      <ReplaceProblemPackageModal
        contestId={contestId}
        target={replaceTarget}
        onClose={() => setReplaceTarget(null)}
        onReplaced={() => {
          void queryClient.invalidateQueries({queryKey: contestQueryKey});
          void queryClient.invalidateQueries({queryKey: bookletsKey});
          void revalidator.revalidate();
        }}
      />

      <StatusMessage
        type={statusMessage?.type || "success"}
        message={statusMessage?.message || ""}
        opened={!!statusMessage}
        onClose={() => setStatusMessage(null)}
      />
    </>
  );
};
