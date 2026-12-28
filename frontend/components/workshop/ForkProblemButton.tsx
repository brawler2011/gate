import {Button, Group, Popover, Select, Stack, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconGitFork} from "@tabler/icons-react";
import {useQuery} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";
import {useNavigate} from "react-router-dom";

import {http, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

type Props = {
  problemId: string;
};

export const ForkProblemButton = ({problemId}: Props): ReactNode => {
  const navigate = useNavigate();
  const [opened, setOpened] = useState(false);
  const [title, setTitle] = useState("");
  const [targetOrgId, setTargetOrgId] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const {data} = useQuery({
    queryKey: ["problem", problemId],
    queryFn: () => unwrap(http.GET("/problems/{id}", {params: {path: {id: problemId}}})),
    enabled: opened,
  });
  const {data: orgsData} = useQuery({
    queryKey: ["organizations-for-fork"],
    queryFn: () => unwrap(http.GET("/organizations", {params: {query: {page: 1, pageSize: 100}}})),
    enabled: opened,
  });

  const writableOrgs = (orgsData?.organizations ?? []).filter((o) => o.permissions.create);
  const resolvedOrgId =
    targetOrgId ??
    (writableOrgs.some((o) => o.id === data?.problem.organization_id)
      ? data?.problem.organization_id ?? null
      : writableOrgs[0]?.id ?? null);

  const fork = async (): Promise<void> => {
    if (!data || !resolvedOrgId) {
      return;
    }
    const targetOrg = writableOrgs.find((o) => o.id === resolvedOrgId);
    setLoading(true);
    const {data: created, error} = await http.POST("/problems/{id}/fork", {
      params: {path: {id: problemId}},
      body: {
        organization_id: resolvedOrgId,
        title: title.trim() || undefined,
      },
    });
    setLoading(false);
    if (error || !created) {
      notifications.show({title: "Ошибка", message: problemMessage(error, "Не удалось форкнуть задачу"), color: "red"});
      return;
    }
    setOpened(false);
    void navigate(`/${targetOrg?.login ?? data.problem.organization_login}/problems/${created.id}`);
  };

  return (
    <Popover opened={opened} onChange={setOpened} position="bottom-end" width={320} shadow="sm" withinPortal>
      <Popover.Target>
        <Button
          size="xs"
          variant="light"
          color="gray"
          leftSection={<IconGitFork size={14} />}
          onClick={() => setOpened((o) => !o)}
        >
          Форкнуть
        </Button>
      </Popover.Target>
      <Popover.Dropdown>
        <Stack gap="xs">
          <Select
            size="xs"
            label="Организация"
            placeholder="Выберите организацию"
            data={writableOrgs.map((o) => ({value: o.id, label: `${o.name} (${o.login})`}))}
            value={resolvedOrgId}
            onChange={setTargetOrgId}
            disabled={writableOrgs.length === 0}
            comboboxProps={{withinPortal: false}}
          />
          <TextInput
            size="xs"
            label="Название копии"
            placeholder={data?.problem.title}
            value={title}
            onChange={(e) => setTitle(e.currentTarget.value)}
          />
          <Group justify="flex-end" mt={4}>
            <Button size="xs" variant="subtle" color="gray" onClick={() => setOpened(false)}>
              Отмена
            </Button>
            <Button size="xs" loading={loading} disabled={!data || !resolvedOrgId} onClick={() => void fork()}>
              Создать копию
            </Button>
          </Group>
        </Stack>
      </Popover.Dropdown>
    </Popover>
  );
};
