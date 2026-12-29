import {ActionIcon, Autocomplete, Badge, Button, Card, Center, Group, Loader, Pagination, Stack, Table, Tabs, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconCheck, IconEdit, IconMail, IconSend, IconTrash, IconUser, IconUserCheck, IconUsersGroup, IconX} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useCallback, useState} from "react";

import {ChangeRoleModal} from "@/components/shared/ChangeRoleModal";
import tableClasses from "@/components/shared/DataTable.module.css";
import {JoinLinkCard} from "@/components/shared/JoinLinkCard";
import {StatusMessage} from '@/components/shared/StatusMessage';
import {useEntityCollection} from "@/hooks/useEntityManagement";
import {useEntitySearch} from "@/hooks/useEntitySearch";
import {usePagedQuery} from "@/hooks/usePagedQuery";
import {http, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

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
  const [processingRequestId, setProcessingRequestId] = useState<string | null>(null);
  const [inviting, setInviting] = useState(false);
  const [cancelingId, setCancelingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const [editingParticipant, setEditingParticipant] = useState<{
    username: string;
    userId: string;
    currentRole: string;
    assignableRoles: string[];
  } | null>(null);
  const [modalOpened, setModalOpened] = useState(false);
  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const pageSize = 10;
  const {
    data: participantsData,
    isPending: loading,
    refetch: loadParticipants,
    page,
    setPage,
  } = usePagedQuery(
    ["contest-members", contestId],
    (currentPage, limit) =>
      unwrap(http.GET("/contests/{contest_id}/members", {
        params: {
          path: {contest_id: contestId},
          query: {page: currentPage, pageSize: limit},
        },
      })),
    pageSize,
  );
  const participants = participantsData?.members ?? [];
  const totalPages = participantsData?.pagination.total_pages ?? 1;

  const contestPath = {contest_id: contestId};
  const invitations = useQuery({
    queryKey: ["contest-invitations", orgLogin, contestLogin],
    queryFn: () => unwrap(http.GET("/contests/{contest_id}/invitations", {params: {path: contestPath}})),
  });
  const pendingInvitations = invitations.data?.invitations ?? [];

  const fetchRequests = useCallback(async () => {
    const {data} = await http.GET("/contests/{contest_id}/requests", {
      params: {path: {contest_id: contestId}},
    });
    return data?.requests;
  }, [contestId]);
  const {items: requests, loading: loadingRequests, reload: loadRequests} = useEntityCollection(fetchRequests);

  const {
    searchQuery,
    setSearchQuery,
    rawResults: searchResults,
    searching,
    selectedId: selectedUserId,
    selectOption: setSelectedUserId,
    reset: resetUserSearch,
  } = useEntitySearch<corev1.UserModel>({
    searchFn: async (query) => {
      const {data: response, error} = await http.GET("/users", {
        params: {query: {page: 1, pageSize: 10, search: query}},
      });
      if (error || !response) {
        return [];
      }
      return response.users;
    },
  });

  const handleInvite = async () => {
    if (!selectedUserId) {
      return;
    }

    setInviting(true);
    const {error} = await http.POST("/contests/{contest_id}/invitations", {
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

    resetUserSearch();
    await invitations.refetch();
  };

  const handleCancelInvitation = async (id: string) => {
    setCancelingId(id);
    const {error} = await http.DELETE("/invitations/{id}", {params: {path: {id}}});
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
    const {error} = await http.DELETE(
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
      assignableRoles: user.permissions.assignable_roles,
    });
    setModalOpened(true);
  };

  const handleChangeRole = async (newRole: string) => {
    if (!editingParticipant) {
      return;
    }

    const {error} = await http.PATCH(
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
    const {error} = await http.PATCH("/contests/{contest_id}/requests/{id}", {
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
    const {error} = await http.PATCH("/contests/{contest_id}/requests/{id}", {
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
          load={() => unwrap(http.GET("/contests/{contest_id}/join-link", {params: {path: contestPath}}))}
          reset={() => unwrap(http.PUT("/contests/{contest_id}/join-link", {params: {path: contestPath}}))}
          disable={async () => {
            const {error} = await http.DELETE("/contests/{contest_id}/join-link", {params: {path: contestPath}});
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
                            <Text fw={500}>{user.display_name && `${user.display_name} `}@{user.username}</Text>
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
                        <Text size="sm" c="dimmed">{inv.inviter_username ? `@${inv.inviter_username}` : "API организации"}</Text>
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
          roleOptions={ROLE_OPTIONS.filter(({value}) =>
            value === editingParticipant.currentRole || editingParticipant.assignableRoles.includes(value))}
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
