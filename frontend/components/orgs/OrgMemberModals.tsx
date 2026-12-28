import {Button, Group, Loader, Modal, Select, Stack, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconCheck, IconSend} from "@tabler/icons-react";
import {useState, type ReactNode} from "react";

import {useEntitySearch} from "@/hooks/useEntitySearch";
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {InviteOrganizationMemberRequestModel, OrganizationJoinRequestModel, UserModel} from "@/contracts/core/v1/schema";

type OrgRoleOption = {
  label: string;
  value: string;
  color: string;
};

interface InviteOrgMemberModalProps {
  opened: boolean;
  onClose: () => void;
  orgLogin: string;
  inviteRoles: OrgRoleOption[];
  onInvited: () => void;
}

export const InviteOrgMemberModal = ({
  opened,
  onClose,
  orgLogin,
  inviteRoles,
  onInvited,
}: InviteOrgMemberModalProps): ReactNode => {
  const {
    searchQuery,
    setSearchQuery,
    results: searchResults,
    searching,
    selectedId: selectedUserId,
    selectOption: setSelectedUserId,
    reset: resetUserSearch,
  } = useEntitySearch<UserModel>({
    searchFn: async (query) => {
      const {data} = await http.GET("/users", {
        params: {query: {page: 1, pageSize: 10, search: query}},
      });
      return data?.users ?? [];
    },
    mapToItem: (u) => ({value: u.id, label: u.username}),
  });
  const [selectedRole, setSelectedRole] = useState<string>("member");
  const [inviting, setInviting] = useState(false);

  const handleInvite = async () => {
    if (!selectedUserId) {
      return;
    }
    setInviting(true);
    const {error} = await http.POST("/organizations/{login}/invitations", {
      params: {path: {login: orgLogin}},
      body: {
        user_id: selectedUserId,
        role: selectedRole as InviteOrganizationMemberRequestModel["role"],
      },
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
    notifications.show({
      title: "Успех",
      message: "Приглашение отправлено пользователю",
      color: "green",
    });
    onClose();
    resetUserSearch();
    onInvited();
  };

  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title="Пригласить участника в организацию"
      centered
    >
      <Stack gap="md">
        <Select
          label="Пользователь"
          placeholder="Введите имя пользователя..."
          searchable
          clearable
          value={selectedUserId}
          onChange={setSelectedUserId}
          data={searchResults}
          searchValue={searchQuery}
          onSearchChange={setSearchQuery}
          nothingFoundMessage={
            searchQuery.length < 2
              ? "Введите минимум 2 символа"
              : "Пользователь не найден"
          }
          rightSection={searching ? <Loader size="xs" /> : null}
        />
        <Select
          label="Роль в организации"
          data={inviteRoles}
          value={selectedRole}
          onChange={(v) => setSelectedRole(v ?? "member")}
        />
        <Group justify="flex-end" mt="md">
          <Button variant="default" onClick={onClose}>
            Отмена
          </Button>
          <Button
            onClick={handleInvite}
            loading={inviting}
            disabled={!selectedUserId}
            leftSection={<IconSend size={16} />}
          >
            Отправить приглашение
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};

interface ApproveJoinRequestModalProps {
  opened: boolean;
  onClose: () => void;
  request: OrganizationJoinRequestModel | null;
  roleOptions: OrgRoleOption[];
  role: string;
  onRoleChange: (role: string) => void;
  loading: boolean;
  onConfirm: () => void;
}

export const ApproveJoinRequestModal = ({
  opened,
  onClose,
  request,
  roleOptions,
  role,
  onRoleChange,
  loading,
  onConfirm,
}: ApproveJoinRequestModalProps): ReactNode => (
  <Modal
    opened={opened}
    onClose={onClose}
    title={`Одобрить заявку @${request?.username}`}
    centered
  >
    <Stack gap="md">
      <Text size="sm">
        Выберите роль, с которой пользователь вступит в организацию:
      </Text>
      <Select
        label="Роль"
        data={roleOptions}
        value={role}
        onChange={(v) => onRoleChange(v ?? "member")}
      />
      <Group justify="flex-end" mt="md">
        <Button variant="default" onClick={onClose}>
          Отмена
        </Button>
        <Button
          color="green"
          onClick={onConfirm}
          loading={loading}
          leftSection={<IconCheck size={16} />}
        >
          Подтвердить
        </Button>
      </Group>
    </Stack>
  </Modal>
);
