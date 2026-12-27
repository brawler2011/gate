import {Box, Button, Group, Stack} from "@mantine/core";
import {Link} from "react-router-dom";

import type {ButtonProps} from "@mantine/core";
import type {ComponentType, ReactNode} from "react";

interface SettingsNavProps {
  activeSection: string;
  sections: readonly {
    key: string;
    label: string;
    icon: ComponentType<{size?: string | number; color?: string}>;
    to?: string;
  }[];
  basePath?: string;
  mobile?: boolean;
  sidebarWidth?: number;
  iconSize?: number;
}

const getTabStyles = (isActive: boolean): ButtonProps["styles"] => ({
  root: {
    backgroundColor: isActive ? "var(--gate-bg-active)" : "transparent",
    color: isActive ? "var(--gate-text-primary)" : "var(--gate-text-secondary)",
    border: "1px solid transparent",
    fontWeight: 500,
    transition: "background-color 120ms ease, color 120ms ease",
    "&:hover": {
      backgroundColor: isActive ? "var(--gate-bg-active)" : "var(--gate-bg-hover)",
      color: "var(--gate-text-primary)",
    },
  },
  section: {
    color: "inherit",
  },
});

export const SettingsNav = ({
  activeSection,
  sections,
  basePath = "",
  mobile = false,
  sidebarWidth = 250,
  iconSize = mobile ? 16 : 20,
}: SettingsNavProps): ReactNode => {
  const buttons = sections.map(({key, label, icon: Icon, to}) => {
    const isActive = activeSection === key;
    return (
      <Button
        key={key}
        component={Link}
        to={to ?? `${basePath}?section=${key}`}
        style={{textDecoration: "none"}}
        variant="transparent"
        size={mobile ? "xs" : "sm"}
        leftSection={<Icon size={iconSize} color="currentColor" />}
        fullWidth={!mobile}
        justify={mobile ? undefined : "flex-start"}
        data-active={isActive || undefined}
        styles={getTabStyles(isActive)}
      >
        {label}
      </Button>
    );
  });

  return mobile ? (
    <Box hiddenFrom="sm" w="100%" mb="md">
      <Group gap="xs">{buttons}</Group>
    </Box>
  ) : (
    <Box visibleFrom="sm" style={{width: sidebarWidth, flexShrink: 0}}>
      <Stack gap="xs">{buttons}</Stack>
    </Box>
  );
};
