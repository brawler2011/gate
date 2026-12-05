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
      p="lg"
      radius="md"
      style={{borderColor: "var(--mantine-color-default-border)"}}
    >
      <Stack gap="md">
        {(title || actions) && (
          <Group justify="space-between" wrap="nowrap" gap="sm">
            <Text fw={600} size="sm" tt="uppercase" c="dimmed" style={{letterSpacing: "0.05em"}}>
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
