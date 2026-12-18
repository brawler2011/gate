export const getTabStyles = (isActive: boolean): Record<string, Record<string, unknown>> => ({
  root: {
    backgroundColor: isActive ? "var(--gate-bg-active)" : "transparent",
    color: isActive ? "var(--gate-text-primary)" : "var(--gate-text-secondary)",
    border: "1px solid transparent",
    fontWeight: isActive ? 600 : 500,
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
