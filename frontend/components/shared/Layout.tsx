import {AppShell, AppShellHeader, AppShellMain, Box} from "@mantine/core";
import React, {type ReactNode} from "react";

import type {AppShellProps} from "@mantine/core";

type LayoutProps = {
    children: React.ReactNode;
    headerConfig?: AppShellProps["header"];
    asideConfig?: AppShellProps["aside"];
    navbarConfig?: AppShellProps["navbar"];
    stylesConfig?: AppShellProps["styles"];
    paddingConfig?: AppShellProps["padding"];
    header?: React.ReactNode;
};

const Layout = ({
  children,
  headerConfig = undefined,
  navbarConfig = undefined,
  asideConfig = undefined,
  stylesConfig = {
    header: {
      position: "static",
    },
    main: {
      paddingTop: `var(--gate-page-pt, 16px)`,
      paddingBottom: `var(--mantine-spacing-lg)`,
    },
  },
  paddingConfig = "sm",
}: LayoutProps): ReactNode => {
  return (
    <AppShell
      header={headerConfig}
      aside={asideConfig}
      navbar={navbarConfig}
      styles={stylesConfig}
      padding={paddingConfig}
    >
      {children}
    </AppShell>
  );
};

const DefaultLayoutClient = ({children, header, ...props}: LayoutProps): ReactNode => {
  return (
    <Layout {...props}>
      <AppShellHeader>
        {header}
      </AppShellHeader>
      <AppShellMain>
        <Box maw="1920px" mx="auto" w="100%">
          {children}
        </Box>
      </AppShellMain>
    </Layout>
  );
};

export {DefaultLayoutClient};
