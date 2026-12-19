import {Box, Group, Paper, Text} from "@mantine/core";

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
      radius="md"
      style={{
        backgroundColor: "var(--gate-bg-surface)",
        borderColor: "var(--gate-border)",
        overflow: "hidden",
      }}
    >
      {(title || actions) && (
        <Group
          justify="space-between"
          wrap="nowrap"
          gap="sm"
          px="md"
          py={8}
          style={{
            backgroundColor: "var(--gate-bg-surface-subtle)",
            borderBottom: "1px solid var(--gate-border-subtle)",
          }}
        >
          <Text fw={600} size="xs" tt="uppercase" c="dimmed" style={{letterSpacing: "0.04em"}}>
            {title}
          </Text>
          {actions}
        </Group>
      )}
      <Box p="md">{children}</Box>
    </Paper>
  );
};
