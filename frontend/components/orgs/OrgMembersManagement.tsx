import {Pagination, ActionIcon, Badge, Button, Center, Group, Loader, Select, Stack, Table, Tabs, Text, Tooltip} from "@mantine/core";
import {useDisclosure} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconCheck, IconMail, IconSend, IconTrash, IconUserCheck, IconUserPlus, IconUsers, IconX} from "@tabler/icons-react";
import {useCallback, useState, type ReactNode} from "react";
import {useRevalidator} from "react-router-dom";

import {BatchCreateUsersModal} from "@/components/orgs/BatchCreateUsersModal";
import {DirectAccessButton} from "@/components/orgs/DirectAccessButton";
import {EditDisplayName} from "@/components/orgs/EditDisplayName";
import {ApproveJoinRequestModal, InviteOrgMemberModal} from "@/components/orgs/OrgMemberModals";
import {ResetManagedPassword} from "@/components/orgs/ResetManagedPassword";
import tableClasses from "@/components/shared/DataTable.module.css";
import {StatusMessage} from "@/components/shared/StatusMessage";
import {useEntityCollection, useEntityMutation} from "@/hooks/useEntityManagement";
import {usePagedQuery} from "@/hooks/usePagedQuery";
import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {OrganizationMemberModel, ResolveOrganizationJoinRequestModel, OrganizationJoinRequestModel} from "@/contracts/core/v1/schema";

const ROLE_OPTIONS = [
  {label: "Владелец", value: "owner", color: "red"},
  {label: "Администратор", value: "admin", color: "orange"},
  {label: "Преподаватель", value: "maintainer", color: "teal"},
  {label: "Участник", value: "member", color: "blue"},
];
// Maintainers may invite only these roles.
const MAINTAINER_INVITE_ROLES = new Set(["maintainer", "member"]);

const getRoleDisplay = (role: string) => {
  return (
    ROLE_OPTIONS.find((r) => r.value === role) ?? {label: role, color: "gray"}
  );
};

type Props = { orgLogin: string; canManageMembers: boolean; batchOrgId?: string; owner?: boolean };

export const OrgMembersManagement = ({orgLogin, canManageMembers, batchOrgId, owner}: Props): ReactNode => {
  const {revalidate} = useRevalidator();
  const inviteRoles = canManageMembers
    ? ROLE_OPTIONS
    : ROLE_OPTIONS.filter((r) => MAINTAINER_INVITE_ROLES.has(r.value));
  const [activeTab, setActiveTab] = useState<string | null>("members");

  const {pendingId: deletingMemberId, run: mutateMembers} = useEntityMutation();

  const {pendingId: cancelingInvitationId, run: mutateInvitations} = useEntityMutation();

  const {pendingId: processingRequestId, run: mutateRequests} = useEntityMutation();
  const [approveModalOpened, {open: openApproveModal, close: closeApproveModal}] = useDisclosure(false);
  const [selectedRequest, setSelectedRequest] = useState<OrganizationJoinRequestModel | null>(null);
  const [approveRole, setApproveRole] = useState<string>("member");

  const [inviteModalOpened, {open: openInviteModal, close: closeInviteModal}] = useDisclosure(false);
  const [batchModalOpened, setBatchModalOpened] = useState(false);

  const [status, setStatus] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const {
    data: membersData, isPending: loadingMembers, refetch: loadMembers, page, setPage, error: membersError,
  } = usePagedQuery(
    ["org-members", orgLogin],
    (page, pageSize) => unwrap(api.GET("/organizations/{login}/members", {params: {path: {login: orgLogin}, query: {page, pageSize}}})),
  );
  const changeRole = api.useMutation("patch", "/organizations/{login}/members", {
    onSuccess: async () => {
      await Promise.all([loadMembers(), revalidate()]);
    },
    onError: (error) => notifications.show({color: "red", message: problemMessage(error)}),
  });
  const members = membersData?.members ?? [];

  const fetchInvitations = useCallback(async () => {
    const {data} = await api.GET("/organizations/{login}/invitations", {
      params: {path: {login: orgLogin}},
    });
    return data?.invitations;
  }, [orgLogin]);
  const {items: invitations, loading: loadingInvitations, reload: loadInvitations} =
    useEntityCollection(fetchInvitations, false);

  const fetchRequests = useCallback(async () => {
    if (!canManageMembers) {
      return [];
    }
    const {data} = await api.GET("/organizations/{login}/requests", {
      params: {path: {login: orgLogin}},
    });
    return data?.requests;
  }, [orgLogin, canManageMembers]);
  const {items: requests, loading: loadingRequests, reload: loadRequests} = useEntityCollection(fetchRequests, false);

  const handleCancelInvitation = async (invitationId: string) => {
    const error = await mutateInvitations(invitationId, async () => {
      const {error} = await api.DELETE("/invitations/{id}", {
        params: {path: {id: invitationId}},
      });
      return error;
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось отменить приглашение"),
        color: "red",
      });
      return;
    }
    notifications.show({
      message: "Приглашение отменено",
      color: "blue",
    });
    loadInvitations();
  };

  const handleRemoveMember = async (userId: string) => {
    const error = await mutateMembers(userId, async () => {
      const {error} = await api.DELETE("/organizations/{login}/members", {
        params: {
          path: {login: orgLogin},
          query: {user_id: userId},
        },
      });
      return error;
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось удалить участника"),
        color: "red",
      });
      return;
    }
    notifications.show({
      message: "Участник удалён",
      color: "blue",
    });
    loadMembers();
  };

  const handleApproveRequest = async () => {
    if (!selectedRequest) {
      return;
    }
    const error = await mutateRequests(selectedRequest.id, async () => {
      const {error} = await api.PATCH("/organizations/{login}/requests/{id}", {
        params: {path: {login: orgLogin, id: selectedRequest.id}},
        body: {status: "approved", role: approveRole as ResolveOrganizationJoinRequestModel["role"]},
      });
      return error;
    });
    closeApproveModal();
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось одобрить заявку"),
        color: "red",
      });
      return;
    }
    notifications.show({
      message: `Заявка пользователя @${selectedRequest.username} одобрена`,
      color: "green",
    });
    loadRequests();
    loadMembers();
  };

  const handleRejectRequest = async (requestId: string, username: string) => {
    const error = await mutateRequests(requestId, async () => {
      const {error} = await api.PATCH("/organizations/{login}/requests/{id}", {
        params: {path: {login: orgLogin, id: requestId}},
        body: {status: "rejected" as const},
      });
      return error;
    });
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
      <Stack gap="md">
        <Tabs value={activeTab} onChange={setActiveTab}>
          <Group justify="space-between" align="center" mb="md" wrap="wrap">
            <Tabs.List>
              <Tabs.Tab
                value="members"
                leftSection={<IconUsers size={16} />}
                rightSection={
                  members.length > 0 ? (
                    <Text size="xs" c="dimmed" fw={500}>
                      {members.length}
                    </Text>
                  ) : null
                }
              >
                Участники
              </Tabs.Tab>
              <Tabs.Tab
                value="invitations"
                leftSection={<IconMail size={16} />}
                rightSection={
                  invitations.length > 0 ? (
                    <Badge size="xs" color="blue" variant="filled">
                      {invitations.length}
                    </Badge>
                  ) : null
                }
              >
                Приглашения
              </Tabs.Tab>
              {canManageMembers && <Tabs.Tab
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
              </Tabs.Tab>}
            </Tabs.List>

            <Group gap="sm">
              <Button
                variant="filled"
                color="blue"
                onClick={openInviteModal}
                leftSection={<IconSend size={16} />}
              >
                Пригласить
              </Button>
              {batchOrgId && (
                <Button
                  variant="light"
                  onClick={() => setBatchModalOpened(true)}
                  leftSection={<IconUserPlus size={16} />}
                >
                  Сгенерировать участников
                </Button>
              )}
            </Group>
          </Group>

          <Tabs.Panel value="members">
            {membersError && <Text c="red">{membersError.message}</Text>}
            {membersData && membersData.pagination.total_pages > 1 && (
              <Pagination value={page} onChange={setPage} total={membersData.pagination.total_pages} />
            )}
            {loadingMembers && (
              <Center py="xl">
                <Loader />
              </Center>
            )}
            {!loadingMembers && members.length === 0 && (
              <Center py="xl">
                <Stack align="center" gap="sm">
                  <IconUsers size={32} color="var(--mantine-color-dimmed)" />
                  <Text size="sm" c="dimmed">
                    Нет участников
                  </Text>
                </Stack>
              </Center>
            )}
            {!loadingMembers && members.length > 0 && (
              <div className={tableClasses.tableContainer}>
                <Table className={tableClasses.table}>
                  <Table.Thead className={tableClasses.thead}>
                    <Table.Tr>
                      <Table.Th>Пользователь</Table.Th>
                      <Table.Th>Роль</Table.Th>
                      <Table.Th>Добавлен</Table.Th>
                      <Table.Th>Действия</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody className={tableClasses.tbody}>
                    {members.map((m) => {
                      const role = getRoleDisplay(m.role);
                      return (
                        <Table.Tr key={m.user_id}>
                          <Table.Td>
                            <Text size="sm" fw={500}>
                              {m.display_name && `${m.display_name} `}@{m.username}
                            </Text>
                          </Table.Td>
                          <Table.Td>
                            {canManageMembers && m.permissions.change_role ? (
                              <Select
                                aria-label={`Роль @${m.username}`}
                                size="xs"
                                w={180}
                                value={m.role}
                                allowDeselect={false}
                                disabled={changeRole.isPending}
                                data={ROLE_OPTIONS.filter(({value}) =>
                                  owner || value === m.role || value === "member" || value === "maintainer")}
                                onChange={(value) => {
                                  if (value && value !== m.role) {
                                    changeRole.mutate({params: {
                                      path: {login: orgLogin},
                                      query: {user_id: m.user_id, role: value as OrganizationMemberModel["role"]},
                                    }});
                                  }
                                }}
                              />
                            ) : <Badge color={role.color} tt="none">{role.label}</Badge>}
                          </Table.Td>
                          <Table.Td>
                            <Text size="sm" c="dimmed">
                              {new Date(m.created_at).toLocaleDateString("ru-RU")}
                            </Text>
                          </Table.Td>
                          <Table.Td>
                            {m.permissions.edit_display_name && (
                              <EditDisplayName login={orgLogin} member={m} onSaved={loadMembers} />
                            )}
                            {m.permissions.reset_password && <ResetManagedPassword login={orgLogin} member={m} />}
                            {canManageMembers && <DirectAccessButton login={orgLogin} target={m.user_id} name={`@${m.username}`} />}
                            {m.permissions.remove && (
                              <Tooltip label="Удалить из организации">
                                <ActionIcon
                                  color="red"
                                  variant="subtle"
                                  aria-label="Удалить из организации"
                                  onClick={() => handleRemoveMember(m.user_id)}
                                  loading={deletingMemberId === m.user_id}
                                >
                                  <IconTrash size={16} />
                                </ActionIcon>
                              </Tooltip>
                            )}
                          </Table.Td>
                        </Table.Tr>
                      );
                    })}
                  </Table.Tbody>
                </Table>
              </div>
            )}
          </Tabs.Panel>

          <Tabs.Panel value="invitations">
            {loadingInvitations && (
              <Center py="xl">
                <Loader />
              </Center>
            )}
            {!loadingInvitations && invitations.length === 0 && (
              <Center py="xl">
                <Stack align="center" gap="sm">
                  <IconMail size={32} color="var(--mantine-color-dimmed)" />
                  <Text size="sm" c="dimmed">
                    Нет активных приглашений
                  </Text>
                </Stack>
              </Center>
            )}
            {!loadingInvitations && invitations.length > 0 && (
              <div className={tableClasses.tableContainer}>
                <Table className={tableClasses.table}>
                  <Table.Thead className={tableClasses.thead}>
                    <Table.Tr>
                      <Table.Th>Пользователь</Table.Th>
                      <Table.Th>Роль</Table.Th>
                      <Table.Th>Пригласил</Table.Th>
                      <Table.Th>Дата</Table.Th>
                      <Table.Th style={{width: 80}}>Действия</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody className={tableClasses.tbody}>
                    {invitations.map((inv) => {
                      const role = getRoleDisplay(inv.role);
                      return (
                        <Table.Tr key={inv.id}>
                          <Table.Td>
                            <Text size="sm" fw={500}>
                              @{inv.username}
                            </Text>
                          </Table.Td>
                          <Table.Td>
                            <Badge color={role.color} variant="filled" size="md" tt="none">
                              {role.label}
                            </Badge>
                          </Table.Td>
                          <Table.Td>
                            <Text size="sm" c="dimmed">
                              @{inv.inviter_username}
                            </Text>
                          </Table.Td>
                          <Table.Td>
                            <Text size="sm" c="dimmed">
                              {new Date(inv.created_at).toLocaleDateString("ru-RU")}
                            </Text>
                          </Table.Td>
                          <Table.Td>
                            <Button
                              size="xs"
                              color="red"
                              variant="subtle"
                              onClick={() => handleCancelInvitation(inv.id)}
                              loading={cancelingInvitationId === inv.id}
                            >
                              Отменить
                            </Button>
                          </Table.Td>
                        </Table.Tr>
                      );
                    })}
                  </Table.Tbody>
                </Table>
              </div>
            )}
          </Tabs.Panel>

          <Tabs.Panel value="requests">
            {loadingRequests && (
              <Center py="xl">
                <Loader />
              </Center>
            )}
            {!loadingRequests && requests.length === 0 && (
              <Center py="xl">
                <Stack align="center" gap="sm">
                  <IconUserCheck size={32} color="var(--mantine-color-dimmed)" />
                  <Text size="sm" c="dimmed">
                    Нет активных заявок на вступление
                  </Text>
                </Stack>
              </Center>
            )}
            {!loadingRequests && requests.length > 0 && (
              <div className={tableClasses.tableContainer}>
                <Table className={tableClasses.table}>
                  <Table.Thead className={tableClasses.thead}>
                    <Table.Tr>
                      <Table.Th>Пользователь</Table.Th>
                      <Table.Th>Комментарий</Table.Th>
                      <Table.Th>Дата заявки</Table.Th>
                      <Table.Th style={{width: 100}}>Решение</Table.Th>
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
                          <Group gap={4} wrap="nowrap">
                            <Tooltip label="Одобрить">
                              <ActionIcon
                                aria-label="Одобрить"
                                color="green"
                                variant="subtle"
                                onClick={() => {
                                  setSelectedRequest(req);
                                  setApproveRole("member");
                                  openApproveModal();
                                }}
                                loading={processingRequestId === req.id}
                              >
                                <IconCheck size={16} />
                              </ActionIcon>
                            </Tooltip>
                            <Tooltip label="Отклонить">
                              <ActionIcon
                                aria-label="Отклонить"
                                color="red"
                                variant="subtle"
                                onClick={() => handleRejectRequest(req.id, req.username)}
                                loading={processingRequestId === req.id}
                              >
                                <IconX size={16} />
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
          </Tabs.Panel>
        </Tabs>
      </Stack>

      <InviteOrgMemberModal
        opened={inviteModalOpened}
        onClose={closeInviteModal}
        orgLogin={orgLogin}
        inviteRoles={inviteRoles}
        onInvited={loadInvitations}
      />

      <ApproveJoinRequestModal
        opened={approveModalOpened}
        onClose={closeApproveModal}
        request={selectedRequest}
        roleOptions={ROLE_OPTIONS}
        role={approveRole}
        onRoleChange={setApproveRole}
        loading={!!processingRequestId}
        onConfirm={handleApproveRequest}
      />

      <BatchCreateUsersModal orgId={batchOrgId}
        opened={batchModalOpened}
        onClose={() => setBatchModalOpened(false)}
        orgLogin={orgLogin}
        onSuccess={loadMembers}
      />
      <StatusMessage
        type={status?.type ?? "success"}
        message={status?.message ?? ""}
        opened={!!status}
        onClose={() => setStatus(null)}
      />
    </>
  );
};
