import {Button, Modal, PasswordInput, Stack} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useState} from "react";

import {api} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ReactNode} from "react";

type Props = {login: string; member: {user_id: string; username: string}};

export const ResetManagedPassword = ({login, member}: Props): ReactNode => {
  const [opened, setOpened] = useState(false);
  const close = () => setOpened(false);
  const reset = api.useMutation("post", "/organizations/{login}/members/{user_id}/password", {
    onSuccess: () => {
      close();
      notifications.show({message: "Пароль изменён, все сеансы завершены", color: "green"});
    },
    onError: (error) => notifications.show({message: problemMessage(error, "Не удалось изменить пароль"), color: "red"}),
  });

  return (
    <>
      <Button size="xs" variant="subtle" onClick={() => setOpened(true)}>Сбросить пароль</Button>
      {opened && (
        <Modal opened onClose={close} title={`Сбросить пароль @${member.username}`}>
          <form onSubmit={(event) => {
            event.preventDefault();
            const password = String(new FormData(event.currentTarget).get("password"));
            reset.mutate({params: {path: {login, user_id: member.user_id}}, body: {password}});
          }}>
            <Stack>
              <PasswordInput name="password" autoComplete="new-password" label="Новый пароль" required minLength={8}
                description="Не менее 8 символов. Все сеансы участника будут завершены." />
              <Button type="submit" loading={reset.isPending}>Сохранить</Button>
            </Stack>
          </form>
        </Modal>
      )}
    </>
  );
};
