import {ActionIcon, Anchor, Badge, Box, Center, Group, Input, SegmentedControl, Stack, Table, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconArchive, IconArchiveOff, IconSearch} from "@tabler/icons-react";
import {useState} from "react";
import {Link, useRevalidator} from "react-router-dom";

import tableClasses from "@/components/shared/DataTable.module.css";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {CreateTeamModal} from "./CreateTeamModal";

import type {TeamModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  teams: TeamModel[];
  orgLogin: string;
  orgId: string;
  canManage?: boolean;
};

type ArchiveFilter = "active" | "archived" | "all";

export const OrgTeamsTab = ({teams, orgLogin, orgId, canManage = true}: Props): ReactNode => {
  const revalidator = useRevalidator();
  const [searchQuery, setSearchQuery] = useState("");
  const [archiveFilter, setArchiveFilter] = useState<ArchiveFilter>("active");
  const [updatingId, setUpdatingId] = useState<string | null>(null);

  const filteredTeams = teams.filter((t) => {
    if (archiveFilter === "active" && t.archived) {
      return false;
    }
    if (archiveFilter === "archived" && !t.archived) {
      return false;
    }
    return t.name.toLowerCase().includes(searchQuery.toLowerCase().trim());
  });

  const toggleArchive = async (team: TeamModel) => {
    setUpdatingId(team.id);
    const {error} = await api.PATCH("/teams/{id}", {
      params: {path: {id: team.id}},
      body: {archived: !team.archived},
    });
    setUpdatingId(null);
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось обновить статус команды"),
        color: "red",
      });
      return;
    }
    notifications.show({
      title: "Готово",
      message: team.archived ? "Команда восстановлена из архива" : "Команда перенесена в архив",
      color: "green",
    });
    void revalidator.revalidate();
  };

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center" wrap="wrap" gap="sm">
        <Input
          placeholder="Поиск команд..."
          leftSection={<IconSearch size={16} />}
          value={searchQuery}
          onChange={(event) => setSearchQuery(event.currentTarget.value)}
          radius="sm"
          size="md"
          style={{flex: 1, minWidth: 200}}
        />
        <SegmentedControl
          size="md"
          value={archiveFilter}
          onChange={(v) => setArchiveFilter(v as ArchiveFilter)}
          data={[
            {label: "Активные", value: "active"},
            {label: "Архив", value: "archived"},
            {label: "Все", value: "all"},
          ]}
        />
        {canManage && <CreateTeamModal orgId={orgId} />}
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
                {canManage && <Table.Th w={56} />}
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
                  {canManage && (
                    <Table.Td>
                      <ActionIcon
                        variant="subtle"
                        color={t.archived ? "blue" : "gray"}
                        loading={updatingId === t.id}
                        title={t.archived ? "Восстановить из архива" : "В архив"}
                        onClick={() => void toggleArchive(t)}
                      >
                        {t.archived ? <IconArchiveOff size={16} /> : <IconArchive size={16} />}
                      </ActionIcon>
                    </Table.Td>
                  )}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Box>
      )}
    </Stack>
  );
};
