import {Anchor, Badge, Button, Drawer, Group, Loader, SegmentedControl, Stack, Switch, Table, Text, TextInput} from "@mantine/core";
import {useDebouncedValue, useDisclosure} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconSearch} from "@tabler/icons-react";
import {useQueryClient} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";
import {Link} from "react-router-dom";

import {getContestStatus} from "@/components/orgs/TeamContestsTab";
import tableClasses from "@/components/shared/DataTable.module.css";
import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

type Target = {login: string; target: string};
type ListProps = Target & {contest: boolean; team?: boolean};

const endpoint = "/organizations/{login}/access/{target_id}";
const roles: Record<string, string> = {
  viewer: "Просмотр", participant: "Участник", moderator: "Модератор",
  owner: "Владелец", admin: "Администратор", editor: "Редактор",
};

export const DirectAccessButton = ({name, ...target}: Target & {name: string}): ReactNode => {
  const [contest, setContest] = useState(false);
  const [opened, {open, close}] = useDisclosure(false);
  return (
    <>
      <Button size="xs" variant="light" onClick={open}>Доступ</Button>
      <Drawer opened={opened} onClose={close} title={`Прямой доступ · ${name}`} position="right" size="lg">
        {opened && (
          <Stack>
            <SegmentedControl fullWidth data={["Задачи", "Контесты"]} value={contest ? "Контесты" : "Задачи"}
              onChange={(v) => setContest(v === "Контесты")} />
            <Text size="sm" c="dimmed">Права через организацию, команды и папки сохраняются отдельно.</Text>
            <AccessList key={String(contest)} {...target} contest={contest} />
          </Stack>
        )}
      </Drawer>
    </>
  );
};

export const AccessList = ({login, target, contest, team = false}: ListProps): ReactNode => {
  const [text, setText] = useState("");
  const [search] = useDebouncedValue(text, 250);
  const [page, setPage] = useState(1);
  const client = useQueryClient();
  const path = {login, target_id: target};
  const query = {contest, team};
  const list = api.useQuery("get", endpoint, {params: {path, query: {...query, search, page}}});
  const options = {
    onError: (error: unknown) => notifications.show({color: "red", message: problemMessage(error)}),
    onSettled: async () => {
      await client.invalidateQueries({queryKey: ["get", endpoint]});
      if (team && contest) {
        await client.invalidateQueries({queryKey: ["team-contests", target]});
      }
    },
  };
  const change = api.useMutation("patch", endpoint, options);
  const removeTeam = api.useMutation("delete", "/contests/{contest_id}/teams", options);
  return (
    <Stack>
      <TextInput placeholder={contest ? "Поиск контеста" : "Поиск задачи"} maxLength={200} value={text}
        leftSection={<IconSearch size={16} />}
        onChange={(e) => {
          setText(e.currentTarget.value);
          setPage(1);
        }} />
      {list.isPending && <Loader size="sm" />}
      {list.error && <ErrorDisplay error={list.error} />}
      {list.data?.items.length === 0 && <Text c="dimmed">Ничего не найдено</Text>}
      {team && list.data && list.data.items.length > 0 && (
        <div className={tableClasses.tableContainer}>
          <Table className={tableClasses.table}>
            <Table.Thead className={tableClasses.thead}>
              <Table.Tr>
                <Table.Th>{contest ? "Контест" : "Задача"}</Table.Th>
                {contest && <Table.Th>Статус</Table.Th>}
                {contest && <Table.Th>Видимость</Table.Th>}
                <Table.Th w={100}>Доступ</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody className={tableClasses.tbody}>
              {list.data.items.map((item) => (
                <Table.Tr key={item.id}>
                  <Table.Td>
                    <Anchor component={Link} to={contest ? `/${login}/${item.contest_login}` : `/${login}/problems/${item.id}`} size="sm">
                      {item.title}
                    </Anchor>
                    {item.role === "moderator" && <Text size="xs" c="dimmed">Модератор</Text>}
                  </Table.Td>
                  {contest && <Table.Td>{getContestStatus(item, list.dataUpdatedAt)}</Table.Td>}
                  {contest && <Table.Td>{item.visibility === "public" ? "Публичный" : "Приватный"}</Table.Td>}
                  <Table.Td>
                    <Switch
                      aria-label={`Доступ к «${item.title}»`}
                      checked={Boolean(item.role)}
                      disabled={
                        change.isPending
                        || removeTeam.isPending
                        || !(item.role ? item.permissions.revoke : item.permissions.grant)
                      }
                      onChange={() => {
                        if (item.role === "moderator") {
                          removeTeam.mutate({params: {path: {contest_id: item.id}, query: {team_id: target}}});
                        } else {
                          change.mutate({params: {path, query: {...query, resource_id: item.id, grant: !item.role}}});
                        }
                      }}
                    />
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </div>
      )}
      {!team && list.data?.items.map(({id, title, role, permissions}) => (
        <Group key={id} wrap="nowrap">
          <Text flex={1} size="sm" style={{overflowWrap: "anywhere"}}>{title}</Text>
          {role && <Badge variant="light">{roles[role] ?? role}</Badge>}
          {(permissions.grant || permissions.revoke) && (
            <Button
              size="xs"
              variant="light"
              color={permissions.revoke ? "red" : "blue"}
              disabled={change.isPending}
              onClick={() => change.mutate({
                params: {path, query: {...query, resource_id: id, grant: permissions.grant}},
              })}>
              {permissions.revoke ? "Отозвать" : "Выдать"}
            </Button>
          )}
        </Group>
      ))}
      {(page > 1 || list.data?.more) && <Group justify="space-between">
        <Button disabled={page === 1} onClick={() => setPage(page - 1)}>Назад</Button>
        <Button disabled={!list.data?.more} onClick={() => setPage(page + 1)}>Далее</Button>
      </Group>}
    </Stack>
  );
};
