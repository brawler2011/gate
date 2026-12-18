"use client";

import {ActionIcon, Autocomplete, Badge, Button, Card, Center, Group, Loader, Pagination, Stack, Table, Tabs, Text} from "@mantine/core";
import {useDebouncedValue} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconCheck, IconEdit, IconMail, IconSend, IconTrash, IconUser, IconUserCheck, IconUsersGroup, IconX} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useCallback, useEffect, useState} from "react";

import tableClasses from "@/components/shared/DataTable.module.css";
import {JoinLinkCard} from "@/components/shared/JoinLinkCard";
import {StatusMessage} from '@/components/shared/StatusMessage';
import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {ChangeRoleModal} from "./ChangeRoleModal";
import {ContestTeamsManagement} from "./ContestTeamsManagement";

import type * as corev1 from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

const ROLE_OPTIONS = [
  {label: "Участник", value: "participant", color: "gray"},
  {label: "Модератор", value: "moderator", color: "yellow"},
  {label: "Создатель", value: "owner", color: "red"},
];

const getRoleDisplay = (role: string) => {
  const roleOption = ROLE_OPTIONS.find(r => r.value === role);
  return roleOption || {label: role, color: "gray"};
};

interface ParticipantsSectionProps {
  orgLogin: string;
  contestLogin: string;
  contestId: string;
  orgId?: string;
}

export const ParticipantsSection = ({
  orgLogin,
  contestLogin,
  contestId,
  orgId,
}: ParticipantsSectionProps): ReactNode => {
  const [activeTab, setActiveTab] = useState<string | null>("users");
  const [participants, setParticipants] = useState<corev1.ContestMemberModel[]>([]);
  const [page, setPage] = useState(1);
  const [totalPages, setTotalPages] = useState(1);
  const [loading, setLoading] = useState(true);

  const [requests, setRequests] = useState<corev1.ContestJoinRequestModel[]>([]);
  const [loadingRequests, setLoadingRequests] = useState(false);
  const [processingRequestId, setProcessingRequestId] = useState<string | null>(null);

  const [searchQuery, setSearchQuery] = useState("");
  const [debouncedQuery] = useDebouncedValue(searchQuery, 300);
  const [searchResults, setSearchResults] = useState<corev1.UserModel[]>([]);
  const [searching, setSearching] = useState(false);
  const [selectedUserId, setSelectedUserId] = useState<string | null>(null);
  const [inviting, setInviting] = useState(false);
  const [cancelingId, setCancelingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const [editingParticipant, setEditingParticipant] = useState<{
    username: string;
    userId: string;
    currentRole: string;
  } | null>(null);
  const [modalOpened, setModalOpened] = useState(false);
  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const pageSize = 10;

  const loadParticipants = useCallback(async () => {
    setLoading(true);
    const {data: response, error} = await api.GET(
      "/contests/{contest_id}/members",
      {
        params: {
          path: {contest_id: contestId},
          query: {page, pageSize},
        },
      },
    );
    setLoading(false);

    if (error || !response) {
      console.error("Failed to load participants:", error);
      return;
    }

    setParticipants(response.members);
    setTotalPages(response.pagination.total_pages);
  }, [contestId, page]);

  const contestPath = {contest_id: contestId};
  const invitations = useQuery({
    queryKey: ["contest-invitations", orgLogin, contestLogin],
    queryFn: () => unwrap(api.GET("/contests/{contest_id}/invitations", {params: {path: contestPath}})),
  });
  const pendingInvitations = invitations.data?.invitations ?? [];

  const loadRequests = useCallback(async () => {
    setLoadingRequests(true);
    const {data} = await api.GET(
      "/contests/{contest_id}/requests",
      {
        params: {path: {contest_id: contestId}},
      },
    );
    setLoadingRequests(false);
    if (data) {
      setRequests(data.requests);
    }
  }, [contestId]);

  useEffect(() => {
    loadParticipants();
    loadRequests();
  }, [loadParticipants, loadRequests]);

  useEffect(() => {
    const searchUsersAsync = async () => {
      if (!debouncedQuery || debouncedQuery.length < 2) {
        setSearchResults([]);
        return;
      }

      setSearching(true);
      const {data: response, error} = await api.GET("/users", {
        params: {
          query: {page: 1, pageSize: 10, search: debouncedQuery},
        },
      });
      setSearching(false);

      if (error || !response) {
        console.error("Failed to search users:", error);
        return;
      }

      setSearchResults(response.users);
    };

    searchUsersAsync();
  }, [debouncedQuery]);

  const handleInvite = async () => {
    if (!selectedUserId) {
      return;
    }

    setInviting(true);
    const {error} = await api.POST("/contests/{contest_id}/invitations", {
      params: {path: contestPath},
      body: {user_id: selectedUserId},
    });
    setInviting(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось отправить приглашение"),
        color: "red",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Приглашение отправлено: пользователь станет участником, когда примет его",
    });

    setSearchQuery("");
    setSelectedUserId(null);
    await invitations.refetch();
  };

  const handleCancelInvitation = async (id: string) => {
    setCancelingId(id);
    const {error} = await api.DELETE("/invitations/{id}", {params: {path: {id}}});
    setCancelingId(null);
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось отменить приглашение"),
        color: "red",
      });
      return;
    }
    await invitations.refetch();
  };

  const handleDeleteParticipant = async (userId: string) => {
    setDeletingId(userId);
    const {error} = await api.DELETE(
      "/contests/{contest_id}/members",
      {
        params: {
          path: {contest_id: contestId},
          query: {user_id: userId},
        },
      },
    );
    setDeletingId(null);

    if (error) {
      console.error("Failed to delete participant:", error);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось удалить участника"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось удалить участника",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Участник удален",
    });

    await loadParticipants();
  };

  const handleEditRole = (user: corev1.ContestMemberModel) => {
    setEditingParticipant({
      username: user.username,
      userId: user.user_id,
      currentRole: user.contest_role,
    });
    setModalOpened(true);
  };

  const handleChangeRole = async (newRole: string) => {
    if (!editingParticipant) {
      return;
    }

    const {error} = await api.PATCH(
      "/contests/{contest_id}/members",
      {
        params: {
          path: {contest_id: contestId},
          query: {
            user_id: editingParticipant.userId,
            role: newRole as "owner" | "moderator" | "participant",
          },
        },
      },
    );

    setModalOpened(false);

    if (error) {
      console.error("Failed to change role:", error);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось изменить роль"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось изменить роль",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Роль обновлена успешно",
    });

    await loadParticipants();
  };

  const handleApproveRequest = async (requestId: string, username: string) => {
    setProcessingRequestId(requestId);
    const {error} = await api.PATCH("/contests/{contest_id}/requests/{id}", {
      params: {path: {contest_id: contestId, id: requestId}},
      body: {status: "approved"},
    });
    setProcessingRequestId(null);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось одобрить заявку"),
        color: "red",
      });
      return;
    }

    notifications.show({
      message: `Заявка пользователя @${username} одобрена`,
      color: "green",
    });
    loadRequests();
    loadParticipants();
  };

  const handleRejectRequest = async (requestId: string, username: string) => {
    setProcessingRequestId(requestId);
    const {error} = await api.PATCH("/contests/{contest_id}/requests/{id}", {
      params: {path: {contest_id: contestId, id: requestId}},
      body: {status: "rejected"},
    });
    setProcessingRequestId(null);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось отклонить заявку"),
        color: "red",
      });
      return;
    }

    notifications.show({
      message: `Заявка пользователя @${username} отклонена`,
      color: "blue",
    });
    loadRequests();
  };

  return (
    <>
      <Stack mb="md">
        <JoinLinkCard
          queryKey={["contest-join-link", orgLogin, contestLogin]}
          load={() => unwrap(api.GET("/contests/{contest_id}/join-link", {params: {path: contestPath}}))}
          reset={() => unwrap(api.PUT("/contests/{contest_id}/join-link", {params: {path: contestPath}}))}
          disable={async () => {
            const {error} = await api.DELETE("/contests/{contest_id}/join-link", {params: {path: contestPath}});
            if (error) {
              throw new Error(problemMessage(error, "Не удалось выключить ссылку"));
            }
          }}
          description="Кто откроет ссылку, станет участником контеста, даже если не состоит в организации."
        />
      </Stack>
      <Tabs value={activeTab} onChange={setActiveTab} mb="md">
        <Tabs.List>
          <Tabs.Tab
            value="users"
            leftSection={<IconUser size={16} />}
            rightSection={
              participants.length > 0 ? (
                <Text size="xs" c="dimmed" fw={500}>
                  {participants.length}
                </Text>
              ) : null
            }
          >
            Пользователи
          </Tabs.Tab>
          <Tabs.Tab
            value="invitations"
            leftSection={<IconMail size={16} />}
            rightSection={
              pendingInvitations.length > 0 ? (
                <Text size="xs" c="dimmed" fw={500}>
                  {pendingInvitations.length}
                </Text>
              ) : null
            }
          >
            Приглашения
          </Tabs.Tab>
          <Tabs.Tab value="teams" leftSection={<IconUsersGroup size={16} />}>
            Команды
          </Tabs.Tab>
          <Tabs.Tab
            value="requests"
            leftSection={<IconUserCheck size={16} />}
            rightSection={
              requests.length > 0 ? (
                <Badge size="xs" color="orange" variant="filled">
                  {requests.length}
                </Badge>
              ) : null
            }
          >
            Заявки
          </Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="users" pt="md">
          <Stack gap="md">
            <Group gap="md">
              <Autocomplete
                placeholder="Поиск по имени пользователя..."
                value={searchQuery}
                onChange={(value) => {
                  setSearchQuery(value);
                  const selected = searchResults.find(
                    (u) => `${u.username} (${u.role})` === value
                  );
                  setSelectedUserId(selected ? selected.id : null);
                }}
                data={searchResults.map((u) => `${u.username} (${u.role})`)}
                style={{flex: 1}}
                leftSection={searching ? <Loader size="xs" /> : undefined}
              />
              <Button
                onClick={handleInvite}
                loading={inviting}
                disabled={!selectedUserId}
                leftSection={<IconSend size={16} />}
              >
                Пригласить
              </Button>
            </Group>

            {loading && (
              <Center py="xl">
                <Loader />
              </Center>
            )}
            {!loading && participants.length === 0 && (
              <Card withBorder p="xl">
                <Text c="dimmed" ta="center">
                  Участники не найдены
                </Text>
              </Card>
            )}
            {!loading && participants.length > 0 && (
              <Stack gap="md">
                <div className={tableClasses.tableContainer}>
                  <Table className={tableClasses.table}>
                    <Table.Thead className={tableClasses.thead}>
                      <Table.Tr>
                        <Table.Th>Пользователь</Table.Th>
                        <Table.Th style={{textAlign: 'center'}}>Роль</Table.Th>
                        <Table.Th style={{width: 100}}>Действия</Table.Th>
                      </Table.Tr>
                    </Table.Thead>
                    <Table.Tbody className={tableClasses.tbody}>
                      {participants.map((user) => (
                        <Table.Tr key={user.user_id}>
                          <Table.Td>
                            <Text fw={500}>@{user.username}</Text>
                          </Table.Td>
                          <Table.Td style={{textAlign: 'center'}}>
                            <Badge
                              variant="filled"
                              color={getRoleDisplay(user.contest_role).color}
                              tt="none"
                              size="md"
                            >
                              {getRoleDisplay(user.contest_role).label}
                            </Badge>
                          </Table.Td>
                          <Table.Td>
                            <Group gap="xs" wrap="nowrap">
                              {user.permissions.change_role ? (
                                <ActionIcon
                                  color="blue"
                                  variant="subtle"
                                  onClick={() => handleEditRole(user)}
                                >
                                  <IconEdit size={16} />
                                </ActionIcon>
                              ) : (
                                <div style={{width: 28}} />
                              )}
                              <ActionIcon
                                disabled={!user.permissions.remove}
                                color="red"
                                variant="subtle"
                                onClick={() => handleDeleteParticipant(user.user_id)}
                                loading={deletingId === user.user_id}
                              >
                                <IconTrash size={16} />
                              </ActionIcon>
                            </Group>
                          </Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </div>

                {totalPages > 1 && (
                  <Center>
                    <Pagination
                      value={page}
                      onChange={setPage}
                      total={totalPages}
                    />
                  </Center>
                )}
              </Stack>
            )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="invitations" pt="md">
          {invitations.isPending && (
            <Center py="xl">
              <Loader />
            </Center>
          )}
          {!invitations.isPending && pendingInvitations.length === 0 && (
            <Card withBorder p="xl">
              <Text c="dimmed" ta="center">
                Нет приглашений, ожидающих ответа
              </Text>
            </Card>
          )}
          {pendingInvitations.length > 0 && (
            <div className={tableClasses.tableContainer}>
              <Table className={tableClasses.table}>
                <Table.Thead className={tableClasses.thead}>
                  <Table.Tr>
                    <Table.Th>Пользователь</Table.Th>
                    <Table.Th>Пригласил</Table.Th>
                    <Table.Th>Дата</Table.Th>
                    <Table.Th style={{width: 120}} />
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody className={tableClasses.tbody}>
                  {pendingInvitations.map((inv) => (
                    <Table.Tr key={inv.id}>
                      <Table.Td>
                        <Text size="sm" fw={500}>@{inv.username}</Text>
                      </Table.Td>
                      <Table.Td>
                        <Text size="sm" c="dimmed">@{inv.inviter_username}</Text>
                      </Table.Td>
                      <Table.Td>
                        <Text size="sm" c="dimmed">{new Date(inv.created_at).toLocaleDateString("ru-RU")}</Text>
                      </Table.Td>
                      <Table.Td>
                        <Button
                          size="xs"
                          color="red"
                          variant="subtle"
                          onClick={() => handleCancelInvitation(inv.id)}
                          loading={cancelingId === inv.id}
                        >
                          Отменить
                        </Button>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </div>
          )}
        </Tabs.Panel>

        <Tabs.Panel value="teams" pt="md">
          <ContestTeamsManagement contestId={contestId} orgId={orgId} />
        </Tabs.Panel>

        <Tabs.Panel value="requests" pt="md">
          <Stack gap="md">
            {loadingRequests && (
              <Center py="xl">
                <Loader />
              </Center>
            )}
            {!loadingRequests && requests.length === 0 && (
              <Card withBorder p="xl">
                <Text c="dimmed" ta="center">
                  Нет активных заявок на участие в контесте
                </Text>
              </Card>
            )}
            {!loadingRequests && requests.length > 0 && (
              <div className={tableClasses.tableContainer}>
                <Table className={tableClasses.table}>
                  <Table.Thead className={tableClasses.thead}>
                    <Table.Tr>
                      <Table.Th>Пользователь</Table.Th>
                      <Table.Th>Комментарий</Table.Th>
                      <Table.Th>Дата заявки</Table.Th>
                      <Table.Th style={{width: 180}}>Решение</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody className={tableClasses.tbody}>
                    {requests.map((req) => (
                      <Table.Tr key={req.id}>
                        <Table.Td>
                          <Stack gap={2}>
                            <Text size="sm" fw={500}>
                            @{req.username}
                            </Text>
                            {req.email && (
                              <Text size="xs" c="dimmed">
                                {req.email}
                              </Text>
                            )}
                          </Stack>
                        </Table.Td>
                        <Table.Td>
                          <Text size="sm" c={req.message ? undefined : "dimmed"}>
                            {req.message || "—"}
                          </Text>
                        </Table.Td>
                        <Table.Td>
                          <Text size="sm" c="dimmed">
                            {new Date(req.created_at).toLocaleDateString("ru-RU")}
                          </Text>
                        </Table.Td>
                        <Table.Td>
                          <Group gap="xs">
                            <Button
                              size="xs"
                              color="green"
                              variant="filled"
                              leftSection={<IconCheck size={14} />}
                              onClick={() => handleApproveRequest(req.id, req.username)}
                              loading={processingRequestId === req.id}
                            >
                            Одобрить
                            </Button>
                            <Button
                              size="xs"
                              color="red"
                              variant="light"
                              leftSection={<IconX size={14} />}
                              onClick={() => handleRejectRequest(req.id, req.username)}
                              loading={processingRequestId === req.id}
                            >
                            Отклонить
                            </Button>
                          </Group>
                        </Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </div>
            )}
          </Stack>
        </Tabs.Panel>
      </Tabs>

      {editingParticipant && (
        <ChangeRoleModal
          opened={modalOpened}
          onClose={() => setModalOpened(false)}
          participant={{
            username: editingParticipant.username,
            userId: editingParticipant.userId,
          }}
          currentRole={editingParticipant.currentRole}
          onSubmit={handleChangeRole}
        />
      )}

      <StatusMessage
        type={statusMessage?.type || "success"}
        message={statusMessage?.message || ""}
        opened={!!statusMessage}
        onClose={() => setStatusMessage(null)}
      />
    </>
  );
};
