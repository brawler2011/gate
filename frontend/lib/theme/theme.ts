import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Card,
  createTheme,
  defaultVariantColorsResolver,
  Divider,
  Input,
  Menu,
  Modal,
  NavLink,
  Paper,
  parseThemeColor,
  Popover,
  Select,
  Table,
  TextInput,
} from "@mantine/core";

import type {VariantColorsResolver} from "@mantine/core";

const SANS_FONT =
  "'Golos Text Variable', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif";
const MONO_FONT =
  "'JetBrains Mono Variable', ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace";

const BRAND_BLUE = [
  "#EFF6FF",
  "#DBEAFE",
  "#BFDBFE",
  "#93C5FD",
  "#60A5FA",
  "#3B82F6",
  "#2563EB",
  "#1D4ED8",
  "#1E40AF",
  "#1E3A8A",
] as const;

const GRAPHITE_DARK = [
  "#F1F5F9",
  "#CBD5E1",
  "#94A3B8",
  "#64748B",
  "#333A47",
  "#2A303C",
  "#212630",
  "#181B21",
  "#14171C",
  "#111317",
] as const;

// Eliminate dimmed transparent colored fills (Mantine `light`) and loud colored
// outlines (`outline`) in favor of crisp neutral surfaces with 1px borders.
const variantColorResolver: VariantColorsResolver = (input) => {
  const defaultResolved = defaultVariantColorsResolver(input);
  if (input.variant === "light" || input.variant === "outline") {
    const parsed = parseThemeColor({
      color: input.color || input.theme.primaryColor,
      theme: input.theme,
    });
    const isNeutral = parsed.color === "gray" || parsed.color === "dark";
    let textColor: string;
    if (isNeutral) {
      textColor = "var(--gate-text-primary)";
    } else if (parsed.isThemeColor) {
      textColor = `light-dark(var(--mantine-color-${parsed.color}-7), var(--mantine-color-${parsed.color}-4))`;
    } else {
      textColor = parsed.value;
    }

    return {
      background: "var(--gate-bg-surface-subtle)",
      hover: "var(--gate-bg-hover)",
      border: "1px solid var(--gate-border)",
      color: textColor,
    };
  }
  return defaultResolved;
};

export const theme = createTheme({
  fontFamily: SANS_FONT,
  fontFamilyMonospace: MONO_FONT,
  headings: {
    fontFamily: SANS_FONT,
    fontWeight: "600",
  },
  primaryColor: "blue",
  primaryShade: {light: 6, dark: 6},
  defaultRadius: "sm",
  radius: {
    xs: "2px",
    sm: "3px",
    md: "4px",
    lg: "6px",
    xl: "10px",
  },
  colors: {
    blue: BRAND_BLUE,
    dark: GRAPHITE_DARK,
    surface: GRAPHITE_DARK,
  },
  variantColorResolver,
  components: {
    Button: Button.extend({
      defaultProps: {
        radius: "sm",
        size: "sm",
      },
      styles: {
        root: {
          fontWeight: 500,
        },
      },
    }),
    ActionIcon: ActionIcon.extend({
      defaultProps: {
        radius: "sm",
      },
    }),
    Input: Input.extend({
      defaultProps: {
        radius: "sm",
        size: "sm",
      },
    }),
    TextInput: TextInput.extend({
      defaultProps: {
        radius: "sm",
        size: "sm",
      },
    }),
    Select: Select.extend({
      defaultProps: {
        radius: "sm",
        size: "sm",
      },
    }),
    Paper: Paper.extend({
      defaultProps: {
        radius: "md",
      },
    }),
    Card: Card.extend({
      defaultProps: {
        radius: "md",
      },
    }),
    Modal: Modal.extend({
      defaultProps: {
        radius: "md",
      },
      styles: {
        content: {
          backgroundColor: "var(--gate-bg-surface)",
          borderColor: "var(--gate-border)",
        },
      },
    }),
    Menu: Menu.extend({
      styles: {
        dropdown: {
          backgroundColor: "var(--gate-bg-surface)",
          borderColor: "var(--gate-border)",
          borderRadius: "var(--gate-radius-md)",
        },
      },
    }),
    Popover: Popover.extend({
      styles: {
        dropdown: {
          backgroundColor: "var(--gate-bg-surface)",
          borderColor: "var(--gate-border)",
          borderRadius: "var(--gate-radius-md)",
        },
      },
    }),
    Divider: Divider.extend({
      styles: {
        root: {
          borderColor: "var(--gate-border-subtle)",
        },
      },
    }),
    Alert: Alert.extend({
      defaultProps: {
        radius: "md",
      },
      styles: {
        root: {
          backgroundColor: "var(--gate-bg-page)",
          border: "1px solid var(--gate-border)",
        },
      },
    }),
    Badge: Badge.extend({
      defaultProps: {
        radius: "sm",
      },
      styles: {
        root: {
          fontWeight: 500,
          letterSpacing: "0",
          textTransform: "none",
          fontVariantNumeric: "tabular-nums",
        },
      },
    }),
    NavLink: NavLink.extend({
      styles: {
        root: {
          borderRadius: "var(--gate-radius-sm)",
          paddingTop: "6px",
          paddingBottom: "6px",
        },
      },
    }),
    Table: Table.extend({
      defaultProps: {
        verticalSpacing: "xs",
        horizontalSpacing: "md",
      },
    }),
  },
});
