import {Group, Paper, Stack, Title} from "@mantine/core";
import {Link, Outlet} from "react-router-dom";

import logoUrl from "@/assets/gate_logo.svg?no-inline";
import Image from "@/components/shared/Image";

import type {ReactNode} from "react";

const AuthLayout = (): ReactNode => {
  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: "1rem",
        backgroundColor: "var(--mantine-color-body)",
      }}
    >
      <Stack align="center" gap={32} style={{width: "min(550px, calc(100vw - 2rem))"}}>
        <Link to="/" style={{textDecoration: "none", color: "inherit"}}>
          <Group justify="center" gap="md">
            <Image src={logoUrl} alt="Gate" width={56} height={56} priority />
            <Title order={1} fz={36}>
              Gate
            </Title>
          </Group>
        </Link>

        <Paper radius="md" p={32} withBorder shadow="sm" style={{width: "100%"}}>
          <Outlet />
        </Paper>
      </Stack>
    </main>
  );
};

export default AuthLayout;
