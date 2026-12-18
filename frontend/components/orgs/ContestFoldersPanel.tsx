import {
  ActionIcon,
  Badge,
  Button,
  Checkbox,
  Collapse,
  Divider,
  Group,
  Menu,
  Modal,
  NavLink,
  Paper,
  Select,
  Stack,
  Table,
  Text,
  TextInput,
} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {
  IconArchive,
  IconArchiveOff,
  IconChevronDown,
  IconChevronRight,
  IconDotsVertical,
  IconFolder,
  IconFolderPlus,
  IconTrash,
  IconUsers,
} from "@tabler/icons-react";
import {useQuery, useQueryClient} from "@tanstack/react-query";
import {useState} from "react";

import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ContestFolderModel, OrganizationModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  org: OrganizationModel;
  selectedFolderId: string | null;
  onSelectFolder: (folderId: string | null) => void;
};

export const ContestFoldersPanel = ({
  org,
  selectedFolderId,
  onSelectFolder,
}: Props): ReactNode => {
  const queryClient = useQueryClient();
  const [archiveOpen, setArchiveOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [newTitle, setNewTitle] = useState("");
  const [newParentId, setNewParentId] = useState<string | null>(null);
  const [createTeam, setCreateTeam] = useState(true);
  const [creating, setCreating] = useState(false);

  const [teamsModalFolder, setTeamsModalFolder] = useState<ContestFolderModel | null>(null);
  const [selectedTeamId, setSelectedTeamId] = useState<string | null>(null);
  const [selectedRole, setSelectedRole] = useState<"participant" | "moderator">("participant");
  const [attaching, setAttaching] = useState(false);

  const foldersQueryKey = ["contest-folders", org.login];
  const {data: foldersData} = useQuery({
    queryKey: foldersQueryKey,
    queryFn: () =>
      unwrap(api.GET("/organizations/{login}/contest-folders", {params: {path: {login: org.login}}})),
  });

  const {data: teamsData} = useQuery({
    queryKey: ["org-teams-for-folders", org.id],
    enabled: teamsModalFolder !== null,
    queryFn: () =>
      unwrap(api.GET("/teams", {params: {query: {organization_id: org.id, page: 1, pageSize: 100, archived: false}}})),
  });

  const allFolders = foldersData?.folders ?? [];
  const activeModalFolder = teamsModalFolder
    ? allFolders.find((f) => f.id === teamsModalFolder.id) ?? teamsModalFolder
    : null;

  const buildTree = (list: ContestFolderModel[]) => {
    const roots = list.filter((f) => !f.parent_id);
    const children = new Map<string, ContestFolderModel[]>();
    for (const f of list) {
      if (f.parent_id) {
        const arr = children.get(f.parent_id) ?? [];
        arr.push(f);
        children.set(f.parent_id, arr);
      }
    }
    return {roots, children};
  };

  const activeTree = buildTree(allFolders.filter((f) => !f.archived));
  const archivedTree = buildTree(allFolders.filter((f) => f.archived));
  const selectedIsArchived =
    selectedFolderId !== null && allFolders.some((f) => f.id === selectedFolderId && f.archived);
  const isArchiveExpanded = archiveOpen || selectedIsArchived;

  const handleCreate = async () => {
    const title = newTitle.trim();
    if (!title) {
      return;
    }
    setCreating(true);
    const {error} = await api.POST("/organizations/{login}/contest-folders", {
      params: {path: {login: org.login}},
      body: {
        title,
        parent_id: newParentId ?? undefined,
        create_team: createTeam,
      },
    });
    setCreating(false);
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось создать папку"),
        color: "red",
      });
      return;
    }
    setCreateOpen(false);
    setNewTitle("");
    setNewParentId(null);
    setCreateTeam(true);
    notifications.show({title: "Готово", message: "Папка создана", color: "green"});
    await queryClient.invalidateQueries({queryKey: foldersQueryKey});
  };

  const handleToggleArchive = async (folder: ContestFolderModel) => {
    const {error} = await api.PATCH("/organizations/{login}/contest-folders/{folder_id}", {
      params: {path: {login: org.login, folder_id: folder.id}},
      body: {archived: !folder.archived, archive_teams: true},
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось обновить папку"),
        color: "red",
      });
      return;
    }
    if (selectedFolderId === folder.id) {
      onSelectFolder(null);
    }
    notifications.show({
      title: "Готово",
      message: folder.archived ? "Папка восстановлена из архива" : "Папка и её команды перенесены в архив",
      color: "green",
    });
    await queryClient.invalidateQueries({queryKey: foldersQueryKey});
  };

  const handleDelete = async (folder: ContestFolderModel) => {
    const {error} = await api.DELETE("/organizations/{login}/contest-folders/{folder_id}", {
      params: {path: {login: org.login, folder_id: folder.id}},
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось удалить папку"),
        color: "red",
      });
      return;
    }
    if (selectedFolderId === folder.id) {
      onSelectFolder(null);
    }
    notifications.show({title: "Готово", message: "Папка удалена (контесты сохранены)", color: "green"});
    await queryClient.invalidateQueries({queryKey: foldersQueryKey});
  };

  const handleAttachTeam = async () => {
    if (!activeModalFolder || !selectedTeamId) {
      return;
    }
    setAttaching(true);
    const {error} = await api.POST("/organizations/{login}/contest-folders/{folder_id}/teams", {
      params: {path: {login: org.login, folder_id: activeModalFolder.id}},
      body: {team_id: selectedTeamId, role: selectedRole},
    });
    setAttaching(false);
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось привязать команду"),
        color: "red",
      });
      return;
    }
    setSelectedTeamId(null);
    await queryClient.invalidateQueries({queryKey: foldersQueryKey});
  };

  const handleDetachTeam = async (teamId: string) => {
    if (!activeModalFolder) {
      return;
    }
    const {error} = await api.DELETE("/organizations/{login}/contest-folders/{folder_id}/teams/{team_id}", {
      params: {path: {login: org.login, folder_id: activeModalFolder.id, team_id: teamId}},
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось отвязать команду"),
        color: "red",
      });
      return;
    }
    await queryClient.invalidateQueries({queryKey: foldersQueryKey});
  };

  if (allFolders.length === 0 && !org.permissions.create) {
    return null;
  }

  const renderFolderActions = (folder: ContestFolderModel) => {
    if (!org.permissions.manage) {
      return null;
    }
    return (
      <Menu position="bottom-end" withinPortal>
        <Menu.Target>
          <ActionIcon
            size={30}
            radius="xs"
            variant="subtle"
            color="gray"
            title="Действия с папкой"
            style={{marginRight: -6, marginTop: -4, marginBottom: -4}}
            onClick={(e) => e.stopPropagation()}
          >
            <IconDotsVertical size={15} />
          </ActionIcon>
        </Menu.Target>
        <Menu.Dropdown onClick={(e) => e.stopPropagation()}>
          <Menu.Item leftSection={<IconUsers size={14} />} onClick={() => setTeamsModalFolder(folder)}>
            Команды папки ({folder.teams.length})
          </Menu.Item>
          <Menu.Item
            leftSection={folder.archived ? <IconArchiveOff size={14} /> : <IconArchive size={14} />}
            onClick={() => void handleToggleArchive(folder)}
          >
            {folder.archived ? "Восстановить из архива" : "В архив"}
          </Menu.Item>
          <Menu.Divider />
          <Menu.Item color="red" leftSection={<IconTrash size={14} />} onClick={() => void handleDelete(folder)}>
            Удалить папку
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    );
  };

  const renderTree = (
    tree: {roots: ContestFolderModel[]; children: Map<string, ContestFolderModel[]>},
    dimmed = false,
  ) =>
    tree.roots.map((root) => {
      const children = tree.children.get(root.id) ?? [];
      return (
        <Stack key={root.id} gap={2}>
          <NavLink
            label={
              <Text size="sm" c={dimmed ? "dimmed" : undefined} truncate>
                {root.title}
              </Text>
            }
            leftSection={<IconFolder size={15} />}
            rightSection={renderFolderActions(root)}
            active={selectedFolderId === root.id}
            onClick={() => onSelectFolder(root.id)}
            style={{borderRadius: "var(--mantine-radius-sm)"}}
          />
          {children.map((child) => (
            <NavLink
              key={child.id}
              pl="lg"
              label={
                <Text size="sm" c={dimmed ? "dimmed" : undefined} truncate>
                  {child.title}
                </Text>
              }
              leftSection={<IconFolder size={14} />}
              rightSection={renderFolderActions(child)}
              active={selectedFolderId === child.id}
              onClick={() => onSelectFolder(child.id)}
              style={{borderRadius: "var(--mantine-radius-sm)"}}
            />
          ))}
        </Stack>
      );
    });

  return (
    <Paper withBorder radius="md" p="xs">
      <Stack gap={2}>
        <Group justify="space-between" align="center" px={8} py={4}>
          <Text size="xs" fw={600} c="dimmed">
            Папки
          </Text>
          {org.permissions.create && (
            <ActionIcon
              size="sm"
              variant="subtle"
              title="Создать папку"
              onClick={() => setCreateOpen(true)}
            >
              <IconFolderPlus size={15} />
            </ActionIcon>
          )}
        </Group>

        <NavLink
          label="Все контесты"
          active={selectedFolderId === null}
          onClick={() => onSelectFolder(null)}
          style={{borderRadius: "var(--mantine-radius-sm)"}}
        />

        {renderTree(activeTree)}

        {archivedTree.roots.length > 0 && (
          <>
            <Divider my={4} />
            <NavLink
              label={
                <Group justify="space-between" wrap="nowrap">
                  <Text size="sm" c="dimmed">
                    Архив
                  </Text>
                  <Badge size="xs" variant="light" color="gray">
                    {archivedTree.roots.length}
                  </Badge>
                </Group>
              }
              leftSection={<IconArchive size={15} />}
              rightSection={isArchiveExpanded ? <IconChevronDown size={14} /> : <IconChevronRight size={14} />}
              onClick={() => setArchiveOpen((prev) => !prev)}
              style={{borderRadius: "var(--mantine-radius-sm)"}}
            />
            <Collapse in={isArchiveExpanded}>
              <Stack gap={2} pt={2}>
                {renderTree(archivedTree, true)}
              </Stack>
            </Collapse>
          </>
        )}
      </Stack>

      <Modal
        opened={createOpen}
        onClose={() => setCreateOpen(false)}
        title="Новая папка контестов"
        centered
      >
        <Stack gap="md">
          <TextInput
            label="Название"
            placeholder="например, Зима 2027 или Параллель B"
            value={newTitle}
            onChange={(e) => setNewTitle(e.currentTarget.value)}
            required
            data-autofocus
          />
          <Select
            label="Родительская папка (необязательно)"
            placeholder="Корневая папка (смена / год)"
            clearable
            data={activeTree.roots.map((f) => ({value: f.id, label: f.title}))}
            value={newParentId}
            onChange={setNewParentId}
          />
          <Checkbox
            label="Создать команду участников для этой папки"
            description="Все контесты внутри папки автоматически станут доступны этой команде"
            checked={createTeam}
            onChange={(e) => setCreateTeam(e.currentTarget.checked)}
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setCreateOpen(false)}>
              Отмена
            </Button>
            <Button loading={creating} disabled={!newTitle.trim()} onClick={() => void handleCreate()}>
              Создать
            </Button>
          </Group>
        </Stack>
      </Modal>

      <Modal
        opened={activeModalFolder !== null}
        onClose={() => setTeamsModalFolder(null)}
        title={activeModalFolder ? `Команды папки «${activeModalFolder.title}»` : "Команды папки"}
        centered
        size="lg"
      >
        {activeModalFolder && (
          <Stack gap="md">
            <Text size="sm" c="dimmed">
              Участники привязанных команд автоматически получают указанную роль во всех контестах
              этой папки (и вложенных папок).
            </Text>
            <Group align="flex-end">
              <Select
                label="Команда"
                placeholder="Выберите команду"
                searchable
                data={(teamsData?.teams ?? []).map((t) => ({value: t.id, label: t.name}))}
                value={selectedTeamId}
                onChange={setSelectedTeamId}
                style={{flex: 1}}
              />
              <Select
                label="Роль"
                data={[
                  {value: "participant", label: "Участник"},
                  {value: "moderator", label: "Модератор"},
                ]}
                value={selectedRole}
                onChange={(v) => setSelectedRole((v as "participant" | "moderator") ?? "participant")}
                w={150}
              />
              <Button loading={attaching} disabled={!selectedTeamId} onClick={() => void handleAttachTeam()}>
                Добавить
              </Button>
            </Group>

            {activeModalFolder.teams.length === 0 ? (
              <Text size="sm" c="dimmed">
                К папке пока не привязана ни одна команда.
              </Text>
            ) : (
              <Table verticalSpacing="xs">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Команда</Table.Th>
                    <Table.Th>Роль</Table.Th>
                    <Table.Th w={48} />
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {activeModalFolder.teams.map((t) => (
                    <Table.Tr key={t.team_id}>
                      <Table.Td>{t.team_name}</Table.Td>
                      <Table.Td>
                        <Badge size="sm" variant="light">
                          {t.role === "moderator" ? "Модератор" : "Участник"}
                        </Badge>
                      </Table.Td>
                      <Table.Td>
                        <ActionIcon
                          color="red"
                          variant="subtle"
                          title="Отвязать команду"
                          onClick={() => void handleDetachTeam(t.team_id)}
                        >
                          <IconTrash size={16} />
                        </ActionIcon>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            )}
          </Stack>
        )}
      </Modal>
    </Paper>
  );
};
