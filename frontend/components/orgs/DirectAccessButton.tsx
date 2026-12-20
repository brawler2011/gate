import {Badge, Button, Drawer, Group, Loader, SegmentedControl, Stack, Text, TextInput} from "@mantine/core";
import {useDebouncedValue, useDisclosure} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {useQueryClient} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";

import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

type Props = {login: string; target: string; name: string; team?: boolean; canRevokeModerator?: boolean};

const endpoint = "/organizations/{login}/access/{target_id}";
const roles: Record<string, string> = {
  viewer: "Просмотр", participant: "Участник", moderator: "Модератор",
  owner: "Владелец", admin: "Администратор", editor: "Редактор",
};

export const DirectAccessButton = (props: Props): ReactNode => {
  const {name, team} = props;
  const [opened, {open, close}] = useDisclosure(false);
  return (
    <>
      <Button size="xs" variant="light" onClick={open}>{team ? "Доступ к задачам и контестам" : "Доступ"}</Button>
      <Drawer opened={opened} onClose={close} title={`Прямой доступ · ${name}`} position="right" size="lg">
        {opened && <AccessList {...props} />}
      </Drawer>
    </>
  );
};

const AccessList = ({login, target, team = false, canRevokeModerator}: Props): ReactNode => {
  const [contest, setContest] = useState(team);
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
      <SegmentedControl fullWidth data={["Задачи", "Контесты"]} value={contest ? "Контесты" : "Задачи"}
        onChange={(v) => {
          setContest(v === "Контесты");
          setPage(1);
          setText("");
        }} />
      <Text size="sm" c="dimmed">Сначала показаны прямые назначения. Права через организацию, команды и папки сохраняются отдельно.</Text>
      <TextInput placeholder="Поиск по названию" maxLength={200} value={text}
        onChange={(e) => {
          setText(e.currentTarget.value);
          setPage(1);
        }} />
      {list.isPending && <Loader size="sm" />}
      {list.error && <ErrorDisplay error={list.error} />}
      {list.data?.items.length === 0 && <Text c="dimmed">Ничего не найдено</Text>}
      {list.data?.items.map(({id, title, role}) => (
        <Group key={id} wrap="nowrap">
          <Text flex={1} size="sm" style={{overflowWrap: "anywhere"}}>{title}</Text>
          {role && <Badge variant="light">{roles[role] ?? role}</Badge>}
          {team && canRevokeModerator && role === "moderator" && (
            <Button size="xs" variant="light" color="red" loading={removeTeam.isPending}
              onClick={() => removeTeam.mutate({params: {path: {contest_id: id}, query: {team_id: target}}})}>
              Отозвать
            </Button>
          )}
          {(!role || role === "viewer" || role === "participant") && (
            <Button size="xs" variant="light" color={role ? "red" : "blue"} disabled={change.isPending}
              onClick={() => change.mutate({params: {path, query: {...query, resource_id: id, grant: !role}}})}>
              {role ? "Отозвать" : "Выдать"}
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
