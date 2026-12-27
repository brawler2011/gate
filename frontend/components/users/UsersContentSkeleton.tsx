import {Container, Group, Skeleton, Stack} from "@mantine/core";

import {UrlSearchInput} from "@/components/shared/UrlSearchInput";
import {UsersRoleFilter} from '@/components/users/UsersRoleFilter';

import type {ReactNode} from "react";

export const UsersContentSkeleton = (): ReactNode => {
  return (
    <Container size="xl" pb="xl">
      <Stack gap="lg">
        <Group grow>
          <UrlSearchInput placeholder="Поиск по пользователям..." />
          <UsersRoleFilter />
        </Group>

        <Stack gap="sm">
          {Array.from({length: 10}).map((_, index) => (
            <Skeleton key={index} height={35} radius="sm" />
          ))}
        </Stack>
      </Stack>
    </Container>
  );
};
