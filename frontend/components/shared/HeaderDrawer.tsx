import {ActionIcon, Anchor, Badge, Button, Divider, Drawer, Group, ScrollArea, Stack} from "@mantine/core";
import {IconBell, IconBuilding, IconMoon, IconSettings, IconSun, IconUser} from "@tabler/icons-react";
import cx from "clsx";
import {Link, useLocation} from "react-router-dom";

import {loginPath, orgPath, userProfilePath} from "@/lib/routes";
import {APP_COLORS} from "@/lib/theme/colors";

import classes from "./Header.module.css";
import {LogoutLink} from "./LogoutLink";

import type {HeaderOrganization} from "./Header";
import type {UserModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type HeaderDrawerProps = {
  opened: boolean;
  onClose: () => void;
  user: UserModel | null;
  organization?: HeaderOrganization;
  unreadCount: number;
  onToggleColorScheme: () => void;
};

export const HeaderDrawer = ({
  opened,
  onClose,
  user,
  organization,
  unreadCount,
  onToggleColorScheme,
}: HeaderDrawerProps): ReactNode => {
  const {pathname} = useLocation();

  return (
    <Drawer
      opened={opened}
      onClose={onClose}
      size="100%"
      hiddenFrom="sm"
      zIndex={1000000}
    >
      <ScrollArea h="calc(100vh - 80px)" mx="-md">
        <Stack gap="xs" p="md">
          {organization && (
            <Anchor
              component={Link}
              to={orgPath(organization)}
              className={classes.link}
              underline="never"
              onClick={onClose}
            >
              {organization.name}
            </Anchor>
          )}
          {user?.role === "admin" && (
            <Anchor
              component={Link}
              to="/admin"
              className={classes.link}
              underline="never"
              onClick={onClose}
            >
              Администрирование
            </Anchor>
          )}

          <Divider my="sm" />

          <Group justify="space-between" align="center">
            <span style={{fontWeight: 600}}>Тема оформления</span>
            <ActionIcon
              onClick={onToggleColorScheme}
              variant="default"
              size="lg"
              aria-label="Toggle color scheme"
            >
              <IconSun
                className={cx(classes.icon, classes.light)}
                stroke={1.5}
              />
              <IconMoon
                className={cx(classes.icon, classes.dark)}
                stroke={1.5}
              />
            </ActionIcon>
          </Group>

          <Divider my="sm" />

          {user ? (
            <Stack gap="sm">
              <Button
                component={Link}
                to={userProfilePath(user.username)}
                variant="light"
                color={APP_COLORS.users}
                leftSection={<IconUser size={20} />}
                fullWidth
                onClick={onClose}
              >
                Профиль
              </Button>
              <Button
                component={Link}
                to="/notifications"
                variant="light"
                color="blue"
                leftSection={<IconBell size={20} />}
                rightSection={
                  unreadCount > 0 ? (
                    <Badge size="sm" color="red" circle>
                      {unreadCount > 99 ? "99+" : unreadCount}
                    </Badge>
                  ) : null
                }
                fullWidth
                onClick={onClose}
              >
                Уведомления
              </Button>
              <Button
                component={Link}
                to="/orgs"
                variant="light"
                color={APP_COLORS.orgs}
                leftSection={<IconBuilding size={20} />}
                fullWidth
                onClick={onClose}
              >
                Организации
              </Button>
              <Button
                component={Link}
                to="/settings"
                variant="light"
                color="gray"
                leftSection={<IconSettings size={20} />}
                fullWidth
                onClick={onClose}
              >
                Настройки
              </Button>
              <LogoutLink variant="outline" fullWidth>
                Выйти
              </LogoutLink>
            </Stack>
          ) : (
            <Button
              component={Link}
              to={loginPath(pathname)}
              variant="filled"
              color={APP_COLORS.actions.primary}
              fullWidth
              onClick={onClose}
            >
              Войти
            </Button>
          )}
        </Stack>
      </ScrollArea>
    </Drawer>
  );
};
