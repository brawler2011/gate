import {Button, CopyButton, Group, Stack, Switch, Text, TextInput} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query";

import type {JoinLinkModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  queryKey: readonly unknown[];
  load: () => Promise<JoinLinkModel>;
  reset: () => Promise<JoinLinkModel>;
  disable: () => Promise<void>;
  description: string;
};

export const JoinLinkCard = ({queryKey, load, reset, disable, description}: Props): ReactNode => {
  const queryClient = useQueryClient();
  const link = useQuery({queryKey, queryFn: load});
  const onError = (error: Error) => notifications.show({title: "Ошибка", message: error.message, color: "red"});
  const resetLink = useMutation({
    mutationFn: reset,
    onSuccess: (data) => queryClient.setQueryData(queryKey, data),
    onError,
  });
  const disableLink = useMutation({
    mutationFn: disable,
    onSuccess: () => queryClient.setQueryData(queryKey, {}),
    onError,
  });
  const updating = resetLink.isPending || disableLink.isPending;
  const token = link.data?.token;
  const url = token ? `${window.location.origin}/join/${token}` : "";

  return (
    <Stack gap="sm">
      <Switch
        label="Ссылка для вступления"
        aria-description={description}
        checked={Boolean(token)}
        disabled={!link.data || updating}
        onChange={(event) => {
          if (event.currentTarget.checked) {
            resetLink.mutate();
          } else {
            disableLink.mutate();
          }
        }}
      />
      {link.isError && <Text size="sm" c="red">{link.error.message}</Text>}
      {token && (
        <>
          <Text size="sm" c="dimmed">{description}</Text>
          <Group gap="xs" wrap="nowrap">
            <TextInput value={url} readOnly style={{flex: 1}} aria-label="Ссылка для вступления" />
            <CopyButton value={url}>
              {({copied, copy}) => (
                <Button variant="light" color={copied ? "teal" : "blue"} onClick={copy}>
                  {copied ? "Скопировано" : "Копировать"}
                </Button>
              )}
            </CopyButton>
          </Group>
          <Button variant="subtle" size="xs" w="fit-content" onClick={() => resetLink.mutate()}
            loading={resetLink.isPending} disabled={disableLink.isPending}>
            Заменить ссылку
          </Button>
        </>
      )}
    </Stack>
  );
};
