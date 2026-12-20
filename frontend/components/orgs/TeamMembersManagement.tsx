import {Pagination, ActionIcon, Badge, Button, Center, Group, Loader, Skeleton, Select, Stack, Table, Text} from "@mantine/core";
import {useDebouncedValue} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconEdit, IconPlus, IconTrash, IconUsers} from "@tabler/icons-react";
import {useState} from "react";

import {ChangeRoleModal} from "@/components/contests/ChangeRoleModal";
import {LinkAnchor} from "@/components/shared";
import tableClasses from "@/components/shared/DataTable.module.css";
import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {StatusMessage} from "@/components/shared/StatusMessage";
import {usePagedQuery} from "@/hooks/usePagedQuery";
import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {TeamMemberModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = { teamId: string };

const TEAM_ROLE_OPTIONS = [
  {label: "Участник (member)", value: "member", color: "gray"},
  {label: "Организатор (maintainer)", value: "maintainer", color: "blue"},
];

const getRoleDisplay = (role: string) => {
  const found = TEAM_ROLE_OPTIONS.find((r) => r.value === role);
  return found || {label: role || "member", color: "gray"};
};

export const TeamMembersManagement = ({teamId}: Props): ReactNode => {
  const [searchQuery, setSearchQuery] = useState("");
  const [debouncedQuery] = useDebouncedValue(searchQuery, 300);
  const {data: users, isFetching: searching} = api.useQuery("get", "/users", {
    params: {query: {page: 1, pageSize: 10, search: debouncedQuery}},
  }, {enabled: debouncedQuery.length >= 2});
  const searchResults = (users?.users ?? []).map((u) => ({value: u.id, label: u.username}));
  const [selectedUserId, setSelectedUserId] = useState<string | null>(null);
  const [selectedRole, setSelectedRole] = useState<string>("member");
  const [adding, setAdding] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [status, setStatus] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [editingMember, setEditingMember] = useState<{
    username: string;
    userId: string;
    currentRole: string;
  } | null>(null);
  const [modalOpened, setModalOpened] = useState(false);

  const {data, isPending: loading, error, refetch: load, page, setPage} = usePagedQuery(
    ["team-members", teamId],
    (page, pageSize) => unwrap(api.GET("/teams/{id}/members", {params: {path: {id: teamId}, query: {page, pageSize}}})),
  );
  const members = data?.members ?? [];

  const handleAdd = async () => {
    if (!selectedUserId) {
      return;
    }
    setAdding(true);
    const {error} = await api.POST("/teams/{id}/members", {
      params: {
        path: {id: teamId},
        query: {
          user_id: selectedUserId,
          role: selectedRole as "maintainer" | "member",
        },
      },
    });
    setAdding(false);
    if (error) {
      const msg = problemMessage(error, "Не удалось добавить участника");
      notifications.show({title: "Ошибка", message: msg, color: "red"});
      setStatus({type: "error", message: msg});
      return;
    }
    setStatus({type: "success", message: "Участник добавлен"});
    setSearchQuery("");
    setSelectedUserId(null);
    await load();
  };

  const handleRemove = async (userId: string) => {
    setDeletingId(userId);
    const {error} = await api.DELETE("/teams/{id}/members", {
      params: {
        path: {id: teamId},
        query: {user_id: userId},
      },
    });
    setDeletingId(null);
    if (error) {
      const msg = problemMessage(error, "Не удалось добавить участника");
      notifications.show({title: "Ошибка", message: msg, color: "red"});
      setStatus({type: "error", message: msg});
      return;
    }
    setStatus({type: "success", message: "Участник удалён"});
    await load();
  };

  const handleEditRole = (member: TeamMemberModel) => {
    setEditingMember({
      username: member.username,
      userId: member.user_id,
      currentRole: member.role || "member",
    });
    setModalOpened(true);
  };

  const handleChangeRole = async (newRole: string) => {
    if (!editingMember) {
      return;
    }

    const {error} = await api.PATCH("/teams/{id}/members", {
      params: {
        path: {id: teamId},
        query: {
          user_id: editingMember.userId,
          role: newRole as "maintainer" | "member",
        },
      },
    });

    setModalOpened(false);

    if (error) {
      const msg = problemMessage(error, "Не удалось добавить участника");
      notifications.show({title: "Ошибка", message: msg, color: "red"});
      setStatus({type: "error", message: msg});
      return;
    }

    setStatus({type: "success", message: "Роль обновлена"});
    await load();
  };

  return (
    <>
      <Stack gap="md">
        <Group gap="sm">
          <Select
            searchable
            clearable
            placeholder="Поиск пользователя..."
            value={selectedUserId}
            onChange={setSelectedUserId}
            searchValue={searchQuery}
            onSearchChange={setSearchQuery}
            data={searchResults}
            rightSection={searching ? <Loader size="xs" /> : null}
            style={{flex: 1}}
          />
          <Select
            value={selectedRole}
            onChange={(v) => setSelectedRole(v || "member")}
            data={[
              {label: "Участник", value: "member"},
              {label: "Организатор", value: "maintainer"},
            ]}
            style={{width: 150}}
          />
          <Button
            onClick={handleAdd}
            loading={adding}
            disabled={!selectedUserId}
            leftSection={<IconPlus size={16} />}
          >
            Добавить
          </Button>
        </Group>

        {loading && (
          <Stack role="status" aria-label="Загрузка участников">
            <Skeleton height={40} />
            <Skeleton height={40} />
            <Skeleton height={40} />
          </Stack>
        )}
        {!loading && error && <ErrorDisplay error={error} />}
        {!loading && !error && members.length === 0 && (
          <Center py="xl">
            <Stack align="center" gap="sm">
              <IconUsers size={32} color="var(--mantine-color-dimmed)" />
              <Text size="sm" c="dimmed">
                Нет участников
              </Text>
            </Stack>
          </Center>
        )}
        {!loading && !error && members.length > 0 && (
          <div className={tableClasses.tableContainer}>
            <Table className={tableClasses.table}>
              <Table.Thead className={tableClasses.thead}>
                <Table.Tr>
                  <Table.Th>Пользователь</Table.Th>
                  <Table.Th style={{textAlign: "center"}}>Роль</Table.Th>
                  <Table.Th>Добавлен</Table.Th>
                  <Table.Th style={{width: 80}}>Действия</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody className={tableClasses.tbody}>
                {members.map((m) => (
                  <Table.Tr key={m.user_id}>
                    <Table.Td>
                      <LinkAnchor href={`/@${m.username}`} size="sm" fw={500}>
                        @{m.username}
                      </LinkAnchor>
                    </Table.Td>
                    <Table.Td style={{textAlign: "center"}}>
                      <Badge
                        variant="filled"
                        color={getRoleDisplay(m.role).color}
                        tt="none"
                        size="md"
                      >
                        {getRoleDisplay(m.role).label}
                      </Badge>
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm" c="dimmed">
                        {new Date(m.created_at).toLocaleDateString("ru-RU")}
                      </Text>
                    </Table.Td>
                    <Table.Td>
                      <Group gap="xs" wrap="nowrap">
                        <ActionIcon
                          disabled={!m.permissions.change_role}
                          color="blue"
                          variant="subtle"
                          onClick={() => handleEditRole(m)}
                        >
                          <IconEdit size={16} />
                        </ActionIcon>
                        <ActionIcon
                          disabled={!m.permissions.remove}
                          color="red"
                          variant="subtle"
                          onClick={() => handleRemove(m.user_id)}
                          loading={deletingId === m.user_id}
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
        )}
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
          onSubmit={handleChangeRole}
        />
      )}

      <StatusMessage
        type={status?.type ?? "success"}
        message={status?.message ?? ""}
        opened={!!status}
        onClose={() => setStatus(null)}
      />
    </>
  );
};
