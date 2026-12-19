import {IconAlertTriangle, IconKey, IconSettings} from "@tabler/icons-react";

import type {ButtonProps} from "@mantine/core";
import type React from "react";

const ORG_SETTINGS_NAV_CONFIG = {
  settings: {label: "Настройки", icon: IconSettings},
  "api-keys": {label: "API-ключи", icon: IconKey},
  danger: {label: "Опасная зона", icon: IconAlertTriangle},
} as const;

export type OrgSettingsNavSectionKey = keyof typeof ORG_SETTINGS_NAV_CONFIG;

export type OrgSettingsNavSection = {
  key: OrgSettingsNavSectionKey;
  label: string;
};

type OrgSettingsIconComponent = React.ComponentType<{
  size?: string | number;
  color?: string;
}>;

export const ORG_SETTINGS_NAV_SECTIONS: readonly OrgSettingsNavSection[] = Object.entries(
  ORG_SETTINGS_NAV_CONFIG,
).map(([key, value]) => ({
  key: key as OrgSettingsNavSectionKey,
  label: value.label,
}));

export const getOrgSettingsIcon = (
  sectionKey: OrgSettingsNavSectionKey,
): OrgSettingsIconComponent => ORG_SETTINGS_NAV_CONFIG[sectionKey].icon;

export const getOrgSettingsNavTabStyles = (isActive: boolean): ButtonProps["styles"] => {
  return {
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
  };
};
