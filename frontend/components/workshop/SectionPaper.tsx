"use client";

import {Group, Paper, Stack, Text} from "@mantine/core";

import type {ReactNode} from "react";

type Props = {
  title?: string;
  actions?: ReactNode;
  children: ReactNode;
};

export const SectionPaper = ({title, actions, children}: Props): ReactNode => {
  return (
    <Paper
      withBorder
      p="md"
      radius="md"
    >
      <Stack gap="sm">
        {(title || actions) && (
          <Group justify="space-between" wrap="nowrap" gap="sm">
            <Text fw={600} size="sm" c="dimmed">
              {title}
            </Text>
            {actions}
          </Group>
        )}
        {children}
      </Stack>
    </Paper>
  );
};
