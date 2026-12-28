import {Button, Group, Modal, Stack, Text} from "@mantine/core";
import {useDisclosure} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconFlag, IconPlayerPlay} from "@tabler/icons-react";
import {useQueryClient} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";

import {formatRemaining} from "@/components/contests/ContestTimer";
import {useVirtualRun} from "@/hooks/useVirtualRun";
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ContestModel} from "@/contracts/core/v1/schema";

const useVirtualRunActions = (contestId: string): {
  busy: boolean;
  startVirtual: (onSuccess: () => void) => Promise<void>;
  finishVirtual: (onSuccess: () => void) => Promise<void>;
} => {
  const client = useQueryClient();
  const [busy, setBusy] = useState(false);
  const path = {contest_id: contestId};

  const runAction = async (
    request: () => Promise<{error?: unknown}>,
    failure: string,
    onSuccess: () => void,
  ): Promise<void> => {
    setBusy(true);
    const {error} = await request();
    if (error) {
      setBusy(false);
      notifications.show({title: "Ошибка", message: problemMessage(error, failure), color: "red"});
      return;
    }
    onSuccess();
    await client.invalidateQueries();
    setBusy(false);
  };

  return {
    busy,
    startVirtual: (onSuccess: () => void) => runAction(
      () => http.POST("/contests/{contest_id}/virtual", {params: {path}}),
      "Не удалось начать виртуальное участие",
      onSuccess,
    ),
    finishVirtual: (onSuccess: () => void) => runAction(
      () => http.PATCH("/contests/{contest_id}/virtual", {params: {path}, body: {finished: true}}),
      "Не удалось завершить виртуальное участие",
      onSuccess,
    ),
  };
};

export const VirtualRunButton = ({contest, orgLogin}: {contest: ContestModel; orgLogin: string}): ReactNode => {
  const {run, replaying} = useVirtualRun(orgLogin, contest.login);
  const {busy, startVirtual, finishVirtual} = useVirtualRunActions(contest.id);
  const [opened, {open, close}] = useDisclosure(false);

  if (run && replaying) {
    return (
      <>
        <Button
          size="xs"
          variant="default"
          leftSection={<IconFlag size={14} />}
          onClick={open}
        >
          Завершить виртуально
        </Button>
        <Modal opened={opened} onClose={close} title="Завершить виртуальное участие?" centered>
          <Stack gap="md">
            <Text size="sm">
              Виртуальное участие будет завершено досрочно. Пройти контест виртуально повторно нельзя.
            </Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={close}>Отмена</Button>
              <Button
                color="red"
                loading={busy}
                onClick={() => void finishVirtual(close)}
              >
                Завершить
              </Button>
            </Group>
          </Stack>
        </Modal>
      </>
    );
  }

  if (!contest.permissions.start_virtual || !contest.start_time || !contest.end_time) {
    return null;
  }

  const duration = formatRemaining(Date.parse(contest.end_time) - Date.parse(contest.start_time));

  return (
    <>
      <Button
        size="xs"
        variant="default"
        leftSection={<IconPlayerPlay size={14} />}
        onClick={open}
      >
        Виртуальное участие
      </Button>
      <Modal opened={opened} onClose={close} title="Начать виртуальное участие?" centered>
        <Stack gap="md">
          <Text size="sm">
            Таймер на {duration} запустится сразу. Монитор будет показывать положение участников
            на тот же момент от начала, а ваши посылки попадут только в виртуальную таблицу.
            Пройти контест виртуально можно один раз.
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={close}>Отмена</Button>
            <Button
              loading={busy}
              onClick={() => void startVirtual(close)}
            >
              Начать
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  );
};
