import {Button, Modal, Stack, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useState} from "react";

import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ReactNode} from "react";

type Props = {
  login: string;
  member: {user_id: string; username: string; display_name?: string};
  onSaved: () => void;
};

export const EditDisplayName = ({login, member, onSaved}: Props): ReactNode => {
  const [opened, setOpened] = useState(false);
  const [name, setName] = useState("");
  const close = () => setOpened(false);
  const update = api.useMutation("patch", "/organizations/{login}/members/{user_id}/display-name", {
    onSuccess: () => {
      close();
      onSaved();
    },
    onError: (error) => notifications.show({message: problemMessage(error, "Не удалось изменить ФИО"), color: "red"}),
  });
  const tooLong = Array.from(name.trim()).length > 120;

  return (
    <>
      <Button size="xs" variant="subtle" onClick={() => {
        setName(member.display_name ?? "");
        setOpened(true);
      }}>
        {member.display_name ? "Изменить ФИО" : "Указать ФИО"}
      </Button>
      <Modal opened={opened} onClose={close} title={`ФИО @${member.username}`}>
        <form onSubmit={(event) => {
          event.preventDefault();
          update.mutate({params: {path: {login, user_id: member.user_id}}, body: {display_name: name.trim() || null}});
        }}>
          <Stack>
            <TextInput label="ФИО в организации" value={name} onChange={(event) => setName(event.currentTarget.value)}
              description="Видно в командах и соревнованиях организации. Оставьте поле пустым, чтобы удалить ФИО."
              error={tooLong && "Не более 120 символов"} />
            <Button type="submit" disabled={tooLong} loading={update.isPending}>Сохранить</Button>
          </Stack>
        </form>
      </Modal>
    </>
  );
};
