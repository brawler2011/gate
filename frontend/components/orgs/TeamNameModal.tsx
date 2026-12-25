import {Button, Group, Modal, Stack, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useState} from "react";
import {useRevalidator} from "react-router-dom";

import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {TeamModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  orgId: string;
  team?: TeamModel;
  onClose: () => void;
};

export const TeamNameModal = ({orgId, team, onClose}: Props): ReactNode => {
  const revalidator = useRevalidator();
  const [name, setName] = useState(team?.name ?? "");
  const trimmed = name.trim();
  const onSuccess = async () => {
    notifications.show({
      color: "green",
      message: team ? "Команда переименована" : "Команда успешно создана",
    });
    await revalidator.revalidate();
    onClose();
  };
  const create = api.useMutation("post", "/teams", {onSuccess});
  const rename = api.useMutation("patch", "/teams/{id}", {onSuccess});
  const mutation = team ? rename : create;
  const disabled = !trimmed || trimmed === team?.name || mutation.isPending;

  const save = () => {
    if (disabled) {
      return;
    }
    if (team) {
      rename.mutate({params: {path: {id: team.id}}, body: {name: trimmed}});
    } else {
      create.mutate({body: {organization_id: orgId, name: trimmed}});
    }
  };

  return (
    <Modal opened onClose={() => !mutation.isPending && onClose()} withCloseButton={!mutation.isPending}
      title={team ? "Переименовать команду" : "Новая команда"} size="sm" centered>
      <form onSubmit={(event) => {
        event.preventDefault();
        save();
      }}>
        <Stack gap="md">
          <TextInput
            label="Название команды"
            placeholder="Моя команда"
            description="От 3 до 64 символов"
            value={name}
            disabled={mutation.isPending}
            error={mutation.isError && problemMessage(mutation.error, team ? "Не удалось переименовать команду" : "Не удалось создать команду")}
            onChange={(event) => {
              setName(event.currentTarget.value);
              mutation.reset();
            }}
            data-autofocus
          />
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose} disabled={mutation.isPending}>Отмена</Button>
            <Button type="submit" loading={mutation.isPending} disabled={disabled}>
              {team ? "Сохранить" : "Создать"}
            </Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
};
