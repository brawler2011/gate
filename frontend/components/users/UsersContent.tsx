import {Center, Container, Group, Skeleton, Stack, Text, Title} from "@mantine/core";

import {UrlSearchInput} from "@/components/shared/UrlSearchInput";
import {UsersRoleFilter} from '@/components/users/UsersRoleFilter';
import {UsersTable} from '@/components/users/UsersTable';
import {api} from "@/lib/api";

import type {ReactNode} from "react";

type UsersContentProps = {
  page: number;
  search?: string;
  role?: string;
};

export const UsersContent = ({page, search, role}: UsersContentProps): ReactNode => {
  const {data, error, isLoading, refetch: mutate} = api.useQuery("get", "/users", {
    params: {
      query: {page, pageSize: 10, search, role: role as ("user" | "admin" | undefined)},
    },
  });

  const users = data?.users || [];
  const pagination = data?.pagination || {page_size: 50, total_items: 0, total_pages: 0, page: page};

  if (error) {
    return (
      <Container size="xl" pb="xl">
        <Center>
          <Stack align="center">
            <Title order={2}>Ошибка при загрузке пользователей</Title>
            <Text c="dimmed">Не удалось загрузить пользователей</Text>
          </Stack>
        </Center>
      </Container>
    );
  }

  return (
    <Container size="xl" pb="xl">
      <Stack gap="lg">

        <Group grow>
          <UrlSearchInput placeholder="Поиск по пользователям..." />
          <UsersRoleFilter />
        </Group>

        {isLoading ? (
          <Stack gap="sm">
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
          </Stack>
        ) : (
          <UsersTable
            users={users}
            pagination={pagination}
            page={page}
            search={search}
            role={role}
            onRefresh={() => mutate()}
          />
        )}
      </Stack>
    </Container>
  );
};
