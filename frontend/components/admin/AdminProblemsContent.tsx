import {ActionIcon, Badge, Box, Center, Container, Group, Skeleton, Stack, Table, Text, TextInput, Title, Tooltip} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconFileCode, IconSearch, IconTrash} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useEffect, useRef, useState} from "react";
import {useNavigate, useSearchParams} from "react-router-dom";

import {DeleteProblemModal} from "@/components/problems/DeleteProblemModal";
import classes from "@/components/shared/DataTable.module.css";
import {RoutePagination} from '@/components/shared/Pagination';
import {TruncatedWithCopy} from '@/components/shared/TruncatedWithCopy';
import {api, unwrap} from "@/lib/api";
import {formatDate} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import type {ProblemsListItemModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type AdminProblemsContentProps = {
  page: number;
  search?: string;
};

export const AdminProblemsContent = ({page, search}: AdminProblemsContentProps): ReactNode => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const [searchInput, setSearchInput] = useState(search || "");
  const searchTimeoutRef = useRef<NodeJS.Timeout | undefined>(undefined);
  const isFirstRender = useRef(true);

  const [deleteModalOpened, setDeleteModalOpened] = useState(false);
  const [problemToDelete, setProblemToDelete] = useState<ProblemsListItemModel | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    setSearchInput(search || "");
  }, [search]);

  useEffect(() => {
    if (isFirstRender.current) {
      isFirstRender.current = false;
      return;
    }

    const urlSearch = searchParams.get("search") || "";
    if (searchInput === urlSearch) {
      return;
    }

    if (searchTimeoutRef.current) {
      clearTimeout(searchTimeoutRef.current);
    }

    searchTimeoutRef.current = setTimeout(() => {
      const params = new URLSearchParams(searchParams);
      params.delete("page");
      if (searchInput) {
        params.set("search", searchInput);
      } else {
        params.delete("search");
      }
      const query = params.toString();
      navigate(`/admin/problems${query ? `?${query}` : ""}`);
    }, 300);

    return () => {
      if (searchTimeoutRef.current) {
        clearTimeout(searchTimeoutRef.current);
      }
    };
  }, [searchInput, navigate, searchParams]);

  const {data, error, isLoading, refetch: mutate} = useQuery({
    queryKey: ["admin-problems", page, search],
    queryFn: () =>
      unwrap(
        api.GET("/problems", {
          params: {
            query: {page, pageSize: 10, search},
          },
        }),
      ),
  });

  const problems = data?.problems || [];
  const pagination = data?.pagination || {page_size: 50, total_items: 0, total_pages: 0, page: page};

  const handleDeleteClick = (e: React.MouseEvent, problem: ProblemsListItemModel) => {
    e.stopPropagation();
    setProblemToDelete(problem);
    setDeleteModalOpened(true);
  };

  const handleDeleteConfirm = async () => {
    if (!problemToDelete) {
      return;
    }

    setDeletingId(problemToDelete.id);
    try {
      const {error: err} = await api.DELETE("/problems/{id}", {
        params: {path: {id: problemToDelete.id}},
      });
      if (err) {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(err, "Не удалось удалить задачу"),
          color: "red",
        });
        throw new Error(problemMessage(err));
      }

      notifications.show({
        title: "Успех",
        message: "Задача успешно удалена",
        color: "green",
      });
      mutate();
    } finally {
      setDeletingId(null);
      setProblemToDelete(null);
    }
  };

  if (error) {
    return (
      <Container size="xl" pb="md">
        <Center>
          <Stack align="center">
            <Title order={2}>Ошибка при загрузке задач</Title>
            <Text c="dimmed">{error.message}</Text>
          </Stack>
        </Center>
      </Container>
    );
  }

  const totalPages = pagination.total_pages || 1;
  const queryParams: Record<string, string | number | undefined> = {};
  if (search) {
    queryParams.search = search;
  }

  return (
    <Container size="xl" pb="md">
      <Stack gap="md">
        <TextInput
          placeholder="Поиск задач..."
          leftSection={<IconSearch size={16} />}
          value={searchInput}
          onChange={(e) => setSearchInput(e.currentTarget.value)}
          style={{maxWidth: 400}}
        />

        {isLoading && (
          <Stack gap="sm">
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
          </Stack>
        )}
        {!isLoading && problems.length === 0 && (
          <Center py="xl">
            <Text c="dimmed">Задачи не найдены</Text>
          </Center>
        )}
        {!isLoading && problems.length > 0 && (
          <>
            <Box className={classes.tableContainer}>
              <Table className={classes.table} verticalSpacing="xs">
                <Table.Thead className={classes.thead}>
                  <Table.Tr>
                    <Table.Th style={{width: "30%"}}>Название</Table.Th>
                    <Table.Th style={{width: "20%"}}>ID</Table.Th>
                    <Table.Th style={{width: "10%"}}>Время</Table.Th>
                    <Table.Th style={{width: "10%"}}>Память</Table.Th>
                    <Table.Th style={{width: "10%"}}>Шаблон</Table.Th>
                    <Table.Th style={{width: "10%"}}>Создана</Table.Th>
                    <Table.Th style={{width: "10%"}}>Действия</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody className={classes.tbody}>
                  {problems.map((problem: ProblemsListItemModel) => (
                    <Table.Tr
                      key={problem.id}
                      onClick={() => navigate(`/${problem.organization_login}/problems/${problem.id}`)}
                    >
                      <Table.Td>
                        <Text className={classes.titleCell} lineClamp={1}>
                          {problem.title}
                        </Text>
                      </Table.Td>
                      <Table.Td>
                        <TruncatedWithCopy value={problem.id} />
                      </Table.Td>
                      <Table.Td>
                        <Text className={classes.metaCell}>{problem.time_limit === null ? "по решениям" : `${problem.time_limit} мс`}</Text>
                      </Table.Td>
                      <Table.Td>
                        <Text className={classes.metaCell}>{problem.memory_limit} МБ</Text>
                      </Table.Td>
                      <Table.Td>
                        <Badge
                          color={problem.is_template ? "blue" : "gray"}
                          variant="light"
                          size="sm"
                        >
                          {problem.is_template ? "Да" : "Нет"}
                        </Badge>
                      </Table.Td>
                      <Table.Td>
                        <Text className={classes.metaCell}>{formatDate(problem.created_at)}</Text>
                      </Table.Td>
                      <Table.Td onClick={(e) => e.stopPropagation()}>
                        <Group gap="xs">
                          <Tooltip label="Посылки по этой задаче">
                            <ActionIcon
                              color="indigo"
                              variant="subtle"
                              onClick={() => navigate(`/admin/submissions?problemId=${problem.id}`)}
                            >
                              <IconFileCode size={16} />
                            </ActionIcon>
                          </Tooltip>
                          <Tooltip label="Удалить задачу">
                            <ActionIcon
                              color="red"
                              variant="subtle"
                              onClick={(e) => handleDeleteClick(e, problem)}
                              loading={deletingId === problem.id}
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
            </Box>

            {totalPages > 1 && (
              <Stack align="center" gap="md">
                <RoutePagination
                  pagination={pagination}
                  baseUrl="/admin/problems"
                  queryParams={queryParams}
                />
              </Stack>
            )}
          </>
        )}
      </Stack>

      {problemToDelete && (
        <DeleteProblemModal
          opened={deleteModalOpened}
          onClose={() => {
            setDeleteModalOpened(false);
            setProblemToDelete(null);
          }}
          problem={{
            id: problemToDelete.id,
            title: problemToDelete.title,
          }}
          onSubmit={handleDeleteConfirm}
        />
      )}
    </Container>
  );
};
