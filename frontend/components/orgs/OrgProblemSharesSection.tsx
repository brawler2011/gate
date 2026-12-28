import {ActionIcon, Button, Divider, Group, Stack, Table, Text, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconPlus, IconTrash} from "@tabler/icons-react";
import {useQuery, useQueryClient} from "@tanstack/react-query";
import {useState} from "react";

import tableClasses from "@/components/shared/DataTable.module.css";
import {http, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ReactNode} from "react";

type Props = {
  orgLogin: string;
};

export const OrgProblemSharesSection = ({orgLogin}: Props): ReactNode => {
  const queryClient = useQueryClient();
  const [targetLogin, setTargetLogin] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const queryKey = ["organization-problem-shares", orgLogin];
  const {data} = useQuery({
    queryKey,
    queryFn: () =>
      unwrap(http.GET("/organizations/{login}/problem-shares", {params: {path: {login: orgLogin}}})),
  });

  const shares = data?.shares ?? [];

  const handleAdd = async () => {
    const trimmed = targetLogin.trim().toLowerCase();
    if (!trimmed) {
      return;
    }
    setSubmitting(true);
    const {error} = await http.POST("/organizations/{login}/problem-shares", {
      params: {path: {login: orgLogin}},
      body: {target_login: trimmed},
    });
    setSubmitting(false);
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось открыть доступ к банку задач"),
        color: "red",
      });
      return;
    }
    setTargetLogin("");
    notifications.show({title: "Готово", message: `Доступ открыт для @${trimmed}`, color: "green"});
    await queryClient.invalidateQueries({queryKey});
  };

  const handleRemove = async (login: string) => {
    const {error} = await http.DELETE("/organizations/{login}/problem-shares/{target_login}", {
      params: {path: {login: orgLogin, target_login: login}},
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось отозвать доступ"),
        color: "red",
      });
      return;
    }
    notifications.show({title: "Готово", message: `Доступ для @${login} отозван`, color: "green"});
    await queryClient.invalidateQueries({queryKey});
  };

  return (
    <Stack gap="md" mt="xl">
      <Divider />
      <Stack gap={4}>
        <Text fw={500}>Доступ к банку задач</Text>
        <Text size="sm" c="dimmed">
          Преподаватели (maintainer и выше) указанных организаций смогут видеть, добавлять в контесты
          и форкать задачи этой организации с видимостью «Дружественные организации». Приватные задачи
          (например, свежие олимпиады) остаются скрытыми.
        </Text>
      </Stack>

      <Group align="flex-end">
        <TextInput
          label="Логин дружественной организации"
          placeholder="например, sch9"
          value={targetLogin}
          onChange={(e) => setTargetLogin(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              void handleAdd();
            }
          }}
          style={{flex: 1}}
        />
        <Button
          leftSection={<IconPlus size={16} />}
          loading={submitting}
          disabled={!targetLogin.trim()}
          onClick={() => void handleAdd()}
        >
          Открыть доступ
        </Button>
      </Group>

      {shares.length === 0 ? (
        <Text size="sm" c="dimmed">
          Банк задач пока не расшарен ни с одной организацией.
        </Text>
      ) : (
        <div className={tableClasses.tableContainer}>
          <Table className={tableClasses.table}>
            <Table.Thead className={tableClasses.thead}>
              <Table.Tr>
                <Table.Th>Организация</Table.Th>
                <Table.Th>Логин</Table.Th>
                <Table.Th w={48} />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody className={tableClasses.tbody}>
              {shares.map((s) => (
                <Table.Tr key={s.id}>
                  <Table.Td>{s.name}</Table.Td>
                  <Table.Td>
                    <Text size="sm" c="dimmed">
                      {s.login}
                    </Text>
                  </Table.Td>
                  <Table.Td>
                    <ActionIcon
                      color="red"
                      variant="subtle"
                      title="Отозвать доступ"
                      onClick={() => void handleRemove(s.login)}
                    >
                      <IconTrash size={16} />
                    </ActionIcon>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </div>
      )}
    </Stack>
  );
};
