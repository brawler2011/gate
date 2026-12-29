import {Pagination, Autocomplete, Badge, Button, Group, Loader, Stack, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconPlus, IconUser} from "@tabler/icons-react";
import {useCallback, useState, type ReactNode} from "react";

import {ChangeRoleModal} from "@/components/shared/ChangeRoleModal";
import {EntityManagementTable} from "@/components/shared/EntityManagementTable";
import {StatusMessage} from "@/components/shared/StatusMessage";
import {useEntitySearch} from "@/hooks/useEntitySearch";
import {usePagedQuery} from "@/hooks/usePagedQuery";
import {http, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type * as corev1 from "@/contracts/core/v1/schema";

const PROBLEM_ROLE_OPTIONS = [
  {label: "Просмотр", value: "viewer", color: "gray"},
  {label: "Редактор", value: "editor", color: "yellow"},
  {label: "Администратор", value: "admin", color: "orange"},
  {label: "Владелец", value: "owner", color: "red"},
];

const getRoleDisplay = (role: string) => {
  const found = PROBLEM_ROLE_OPTIONS.find((r) => r.value === role);
  return found || {label: role, color: "gray"};
};

export interface ProblemMembersManagementProps {
  problemId: string;
}

export const ProblemMembersManagement = ({problemId}: ProblemMembersManagementProps): ReactNode => {
  const [adding, setAdding] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const [editingMember, setEditingMember] = useState<{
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

  const {data, isPending: loading, error, refetch: loadMembers, page, setPage} = usePagedQuery(
    ["problem-members", problemId],
    (page, pageSize) => unwrap(http.GET("/problems/{id}/members", {params: {path: {id: problemId}, query: {page, pageSize}}})),
  );
  const members = data?.members ?? [];

  const searchUsersFn = useCallback(async (query: string) => {
    const {data: response, error} = await http.GET("/users", {
      params: {
        query: {page: 1, pageSize: 10, search: query},
      },
    });
    if (error || !response) {
      return [];
    }
    return response.users;
  }, []);

  const mapUserToItem = useCallback(
    (u: corev1.UserModel) => ({value: u.id, label: u.username, data: u}),
    [],
  );

  const {
    searchQuery,
    setSearchQuery,
    results: searchResults,
    rawResults,
    searching,
    selectedId: selectedUserId,
    selectOption: setSelectedUserId,
    reset: resetSearch,
  } = useEntitySearch<corev1.UserModel>({
    searchFn: searchUsersFn,
    mapToItem: mapUserToItem,
  });

  const handleAddMember = async () => {
    if (!selectedUserId) {
      return;
    }

    setAdding(true);
    const {error} = await http.POST("/problems/{id}/members", {
      params: {
        path: {id: problemId},
        query: {user_id: selectedUserId, role: "viewer"},
      },
    });
    setAdding(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось добавить участника"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось добавить участника",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Участник добавлен",
    });

    resetSearch();
    await loadMembers();
  };

  const handleDeleteMember = async (member: corev1.ProblemMemberModel) => {
    setDeletingId(member.user_id);
    const {error} = await http.DELETE("/problems/{id}/members", {
      params: {
        path: {id: problemId},
        query: {user_id: member.user_id},
      },
    });
    setDeletingId(null);

    if (error) {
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

    await loadMembers();
  };

  const handleEditRole = (member: corev1.ProblemMemberModel) => {
    setEditingMember({
      username: member.username,
      userId: member.user_id,
      currentRole: member.role,
      assignableRoles: member.permissions.assignable_roles,
    });
    setModalOpened(true);
  };

  const handleChangeRole = async (newRole: string) => {
    if (!editingMember) {
      return;
    }

    const {error} = await http.PATCH("/problems/{id}/members", {
      params: {
        path: {id: problemId},
        query: {
          user_id: editingMember.userId,
          role: newRole as corev1.ProblemMemberModel["role"],
        },
      },
    });

    setModalOpened(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось изменить роль участника"),
        color: "red",
      });
      setStatusMessage({
        type: "error",
        message: "Не удалось изменить роль участника",
      });
      return;
    }

    setStatusMessage({
      type: "success",
      message: "Роль участника обновлена",
    });

    await loadMembers();
  };

  return (
    <>
      <Stack gap="md">
        <Stack gap="xs">
          <Text size="sm" fw={500}>
            Добавить участника
          </Text>
          <Group gap="sm">
            <Autocomplete
              placeholder="Поиск пользователя по username..."
              value={searchQuery}
              onChange={setSearchQuery}
              onOptionSubmit={(value) => {
                setSelectedUserId(value);
                const selected = rawResults.find((u) => u.id === value);
                if (selected) {
                  setSearchQuery(selected.username);
                }
              }}
              data={searchResults}
              rightSection={searching && <Loader size="xs" />}
              style={{flex: 1}}
            />
            <Button
              onClick={handleAddMember}
              disabled={!selectedUserId || adding}
              loading={adding}
              leftSection={<IconPlus size={16} />}
            >
              Добавить
            </Button>
          </Group>
        </Stack>

        <EntityManagementTable<corev1.ProblemMemberModel>
          items={members}
          loading={loading}
          getItemKey={(m) => m.user_id}
          emptyMessage="Нет участников. Добавьте участников для совместной работы над задачей"
          emptyIcon={<IconUser size={32} color="var(--mantine-color-dimmed)" />}
          columns={[
            {
              header: "Пользователь",
              render: (m) => (
                <Text size="sm" fw={500}>
                  {m.username}
                </Text>
              ),
            },
            {
              header: "Роль",
              align: "center",
              render: (m) => {
                const role = getRoleDisplay(m.role);
                return (
                  <Badge variant="filled" color={role.color} tt="none" size="md">
                    {role.label}
                  </Badge>
                );
              },
            },
          ]}
          canEdit={(row) => row.permissions.change_role}
          canDelete={(row) => row.permissions.remove}
          onEdit={handleEditRole}
          onDelete={handleDeleteMember}
          deletingId={deletingId}
        />
        {error && <Text c="red">{error.message}</Text>}
        {data && data.pagination.total_pages > 1 && (
          <Pagination value={page} onChange={setPage} total={data.pagination.total_pages} />
        )}
      </Stack>

      {editingMember && (
        <ChangeRoleModal
          opened={modalOpened}
          onClose={() => setModalOpened(false)}
          participant={{
            username: editingMember.username,
            userId: editingMember.userId,
          }}
          currentRole={editingMember.currentRole}
          roleOptions={PROBLEM_ROLE_OPTIONS.filter(({value}) =>
            value === editingMember.currentRole || editingMember.assignableRoles.includes(value))}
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
