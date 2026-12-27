import {ActionIcon, Box, Center, Container, Group, Skeleton, Stack, Table, Text, TextInput, Title} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconSearch, IconTrash} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useEffect, useRef, useState} from "react";
import {useNavigate, useSearchParams} from "react-router-dom";

import classes from "@/components/shared/DataTable.module.css";
import {RoutePagination} from '@/components/shared/Pagination';
import {TruncatedWithCopy} from '@/components/shared/TruncatedWithCopy';
import {api, unwrap} from "@/lib/api";
import {formatDate} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import {DeleteOrgModal} from "./DeleteOrgModal";
import {CreateOrgButton} from "../orgs/CreateOrgButton";

import type {OrganizationModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type AdminOrgsContentProps = {
  page: number;
  search?: string;
};

export const AdminOrgsContent = ({page, search}: AdminOrgsContentProps): ReactNode => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const [searchInput, setSearchInput] = useState(search || "");
  const searchTimeoutRef = useRef<NodeJS.Timeout | undefined>(undefined);
  const isFirstRender = useRef(true);

  const [deleteModalOpened, setDeleteModalOpened] = useState(false);
  const [orgToDelete, setOrgToDelete] = useState<OrganizationModel | null>(null);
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
      navigate(`/admin/orgs${query ? `?${query}` : ""}`);
    }, 300);

    return () => {
      if (searchTimeoutRef.current) {
        clearTimeout(searchTimeoutRef.current);
      }
    };
  }, [searchInput, navigate, searchParams]);

  const {data, error, isLoading, refetch: mutate} = useQuery({
    queryKey: ["admin-orgs", page, search],
    queryFn: () =>
      unwrap(
        api.GET("/organizations", {
          params: {
            query: {page, pageSize: 10, search},
          },
        }),
      ),
  });

  const orgs = data?.organizations || [];
  const pagination = data?.pagination || {page_size: 50, total_items: 0, total_pages: 0, page: page};

  const handleDeleteClick = (e: React.MouseEvent, org: OrganizationModel) => {
    e.stopPropagation();
    setOrgToDelete(org);
    setDeleteModalOpened(true);
  };

  const handleDeleteConfirm = async () => {
    if (!orgToDelete) {
      return;
    }

    setDeletingId(orgToDelete.id);
    try {
      const {error: err} = await api.DELETE("/organizations/{login}", {
        params: {path: {login: orgToDelete.login}},
      });
      if (err) {
        notifications.show({
          title: "Ошибка",
          message: problemMessage(err, "Не удалось удалить организацию"),
          color: "red",
        });
        throw new Error(problemMessage(err));
      }

      notifications.show({
        title: "Успех",
        message: "Организация успешно удалена",
        color: "green",
      });
      mutate();
    } finally {
      setDeletingId(null);
      setOrgToDelete(null);
    }
  };

  if (error) {
    return (
      <Container size="xl" pb="md">
        <Center>
          <Stack align="center">
            <Title order={2}>Ошибка при загрузке организаций</Title>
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
        <Group justify="flex-end" align="center">
          <CreateOrgButton />
        </Group>

        <TextInput
          placeholder="Поиск организаций..."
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

        {!isLoading && orgs.length === 0 && (
          <Center py="xl">
            <Text c="dimmed">Организации не найдены</Text>
          </Center>
        )}

        {!isLoading && orgs.length > 0 && (
          <>
            <Box className={classes.tableContainer}>
              <Table className={classes.table} verticalSpacing="xs">
                <Table.Thead className={classes.thead}>
                  <Table.Tr>
                    <Table.Th style={{width: "30%"}}>Название</Table.Th>
                    <Table.Th style={{width: "25%"}}>ID</Table.Th>
                    <Table.Th style={{width: "25%"}}>Описание</Table.Th>
                    <Table.Th style={{width: "10%"}}>Создана</Table.Th>
                    <Table.Th style={{width: "10%"}}>Действия</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody className={classes.tbody}>
                  {orgs.map((org: OrganizationModel) => (
                    <Table.Tr
                      key={org.id}
                      onClick={() => navigate(`/${org.login}`)}
                    >
                      <Table.Td>
                        <Text className={classes.titleCell} lineClamp={1}>
                          {org.name}
                        </Text>
                      </Table.Td>
                      <Table.Td>
                        <TruncatedWithCopy value={org.id} />
                      </Table.Td>
                      <Table.Td>
                        <Text className={classes.metaCell} lineClamp={1}>
                          {org.description || "—"}
                        </Text>
                      </Table.Td>
                      <Table.Td>
                        <Text className={classes.metaCell}>{formatDate(org.created_at)}</Text>
                      </Table.Td>
                      <Table.Td onClick={(e) => e.stopPropagation()}>
                        <Group gap="xs" wrap="nowrap">
                          <ActionIcon
                            color="red"
                            variant="subtle"
                            onClick={(e) => handleDeleteClick(e, org)}
                            loading={deletingId === org.id}
                          >
                            <IconTrash size={16} />
                          </ActionIcon>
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
                  baseUrl="/admin/orgs"
                  queryParams={queryParams}
                />
              </Stack>
            )}
          </>
        )}
      </Stack>

      {orgToDelete && (
        <DeleteOrgModal
          opened={deleteModalOpened}
          onClose={() => {
            setDeleteModalOpened(false);
            setOrgToDelete(null);
          }}
          org={{
            id: orgToDelete.id,
            name: orgToDelete.name,
          }}
          onSubmit={handleDeleteConfirm}
        />
      )}
    </Container>
  );
};
