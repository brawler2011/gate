import {ActionIcon, Anchor, Badge, Box, Button, Center, Group, Input, SegmentedControl, Stack, Table, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconArchive, IconArchiveOff, IconPencil, IconPlus, IconSearch, IconTrash} from "@tabler/icons-react";
import {useState} from "react";
import {Link, useRevalidator} from "react-router-dom";

import tableClasses from "@/components/shared/DataTable.module.css";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {DeleteTeamModal} from "./DeleteTeamModal";
import {TeamNameModal} from "./TeamNameModal";

import type {TeamModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  teams: TeamModel[];
  orgLogin: string;
  orgId: string;
  canCreate: boolean;
};

type Dialog = {action: "create"} | {action: "rename" | "delete"; team: TeamModel};

type ArchiveFilter = "active" | "archived" | "all";

type TeamActionsProps = {
  team: TeamModel;
  onOpen: (dialog: Dialog) => void;
};

const TeamActions = ({team, onOpen}: TeamActionsProps): ReactNode => {
  const revalidator = useRevalidator();
  const archive = api.useMutation("patch", "/teams/{id}", {
    onSuccess: async (_, {body}) => {
      notifications.show({
        color: "green",
        message: body.archived ? "Команда перенесена в архив" : "Команда восстановлена из архива",
      });
      await revalidator.revalidate();
    },
    onError: (error) => notifications.show({
      color: "red",
      message: problemMessage(error, "Не удалось обновить статус команды"),
    }),
  });

  return (
    <Group gap={4} wrap="nowrap" justify="flex-end">
      {team.permissions.manage && (
        <>
          <ActionIcon variant="subtle" color="gray" title="Переименовать команду"
            disabled={archive.isPending}
            onClick={() => onOpen({action: "rename", team})}>
            <IconPencil size={16} />
          </ActionIcon>
          <ActionIcon
            variant="subtle"
            color={team.archived ? "blue" : "gray"}
            disabled={archive.isPending}
            loading={archive.isPending}
            title={team.archived ? "Восстановить из архива" : "В архив"}
            onClick={() => archive.mutate({params: {path: {id: team.id}}, body: {archived: !team.archived}})}
          >
            {team.archived ? <IconArchiveOff size={16} /> : <IconArchive size={16} />}
          </ActionIcon>
        </>
      )}
      {team.permissions.delete && (
        <ActionIcon variant="subtle" color="red" title="Удалить команду"
          disabled={archive.isPending}
          onClick={() => onOpen({action: "delete", team})}>
          <IconTrash size={16} />
        </ActionIcon>
      )}
    </Group>
  );
};

export const OrgTeamsTab = ({teams, orgLogin, orgId, canCreate}: Props): ReactNode => {
  const [searchQuery, setSearchQuery] = useState("");
  const [archiveFilter, setArchiveFilter] = useState<ArchiveFilter>("active");
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const closeDialog = () => setDialog(null);
  const hasActions = teams.some(({permissions}) => permissions.manage || permissions.delete);

  const filteredTeams = teams.filter((t) => {
    if (archiveFilter === "active" && t.archived) {
      return false;
    }
    if (archiveFilter === "archived" && !t.archived) {
      return false;
    }
    return t.name.toLowerCase().includes(searchQuery.toLowerCase().trim());
  });

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center" wrap="wrap" gap="sm">
        <Input
          placeholder="Поиск команд..."
          leftSection={<IconSearch size={16} />}
          value={searchQuery}
          onChange={(event) => setSearchQuery(event.currentTarget.value)}
          radius="sm"
          size="sm"
          style={{flex: 1, minWidth: 200}}
        />
        <SegmentedControl
          size="sm"
          value={archiveFilter}
          onChange={(v) => setArchiveFilter(v as ArchiveFilter)}
          data={[
            {label: "Активные", value: "active"},
            {label: "Архив", value: "archived"},
            {label: "Все", value: "all"},
          ]}
        />
        {canCreate && (
          <Button size="sm" radius="sm" leftSection={<IconPlus size={16} />} onClick={() => setDialog({action: "create"})}>
            Создать команду
          </Button>
        )}
      </Group>

      {filteredTeams.length === 0 ? (
        <Center py="xl">
          <Text c="dimmed">
            {searchQuery ? "Команды по вашему запросу не найдены" : "Команды не найдены"}
          </Text>
        </Center>
      ) : (
        <Box className={tableClasses.tableContainer}>
          <Table className={tableClasses.table}>
            <Table.Thead className={tableClasses.thead}>
              <Table.Tr>
                <Table.Th>Название</Table.Th>
                <Table.Th>Описание</Table.Th>
                <Table.Th>Создана</Table.Th>
                {hasActions && <Table.Th w={120} />}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody className={tableClasses.tbody}>
              {filteredTeams.map((t) => (
                <Table.Tr key={t.id}>
                  <Table.Td>
                    <Group gap="xs">
                      <Anchor component={Link} to={`/${orgLogin}/teams/${t.id}`} size="sm" fw={500}>
                        {t.name}
                      </Anchor>
                      {t.archived && (
                        <Badge size="xs" variant="light" color="gray">
                          Архив
                        </Badge>
                      )}
                    </Group>
                  </Table.Td>
                  <Table.Td>
                    <Text className={tableClasses.metaCell} style={{whiteSpace: "normal"}}>
                      {t.description ?? "—"}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <Text className={tableClasses.dateCell}>
                      {new Date(t.created_at).toLocaleDateString("ru-RU")}
                    </Text>
                  </Table.Td>
                  {hasActions && (
                    <Table.Td>
                      <TeamActions team={t} onOpen={setDialog} />
                    </Table.Td>
                  )}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Box>
      )}
      {dialog && (dialog.action === "delete"
        ? <DeleteTeamModal team={dialog.team} onClose={closeDialog} />
        : <TeamNameModal orgId={orgId} team={dialog.action === "rename" ? dialog.team : undefined} onClose={closeDialog} />
      )}
    </Stack>
  );
};
