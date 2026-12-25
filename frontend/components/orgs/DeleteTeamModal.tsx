import {Alert, Button, Group, Modal, Stack, Text} from "@mantine/core";
import {useRevalidator} from "react-router-dom";

import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {TeamModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  team: TeamModel;
  onClose: () => void;
};

export const DeleteTeamModal = ({team, onClose}: Props): ReactNode => {
  const revalidator = useRevalidator();
  const remove = api.useMutation("delete", "/teams/{id}", {
    onSuccess: async () => {
      await revalidator.revalidate();
      onClose();
    },
  });

  return (
    <Modal opened onClose={() => !remove.isPending && onClose()} withCloseButton={!remove.isPending}
      title="Удалить команду?" centered>
      <Stack gap="md">
        <Text size="sm">
          Команда <b>«{team.name}»</b> и все её связи с контестами будут удалены безвозвратно.
          Сами контесты сохранятся.
        </Text>
        {remove.isError && <Alert color="red">{problemMessage(remove.error, "Не удалось удалить команду")}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose} disabled={remove.isPending}>Отмена</Button>
          <Button color="red" loading={remove.isPending} onClick={() => remove.mutate({params: {path: {id: team.id}}})}>
            Удалить
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};
