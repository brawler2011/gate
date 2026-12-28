import {ActionIcon, Avatar, Badge, Button, Center, Group, Indicator, Loader, Menu, Skeleton} from "@mantine/core";
import {IconBell, IconBuilding, IconLogout, IconSettings, IconUser} from "@tabler/icons-react";
import {useState, type ReactNode} from "react";
import {Link, useLocation, useNavigate} from "react-router-dom";

import {useSession} from "@/contexts/SessionContext";
import {useUnreadNotificationsCount} from "@/hooks/useUnreadNotificationsCount";
import {http} from "@/lib/api";
import {loginPath, userAvatarUrl, userProfilePath} from "@/lib/routes";
import {APP_COLORS} from "@/lib/theme/colors";

import type {UserModel} from "@/contracts/core/v1/schema";

export const HeaderUserMenu = ({user: propUser}: {user?: UserModel | null}): ReactNode => {
  const {pathname} = useLocation();
  const navigate = useNavigate();
  const {user: sessionUser, setUser, isLoading} = useSession();
  const user = propUser !== undefined ? propUser : sessionUser;
  const {unreadCount} = useUnreadNotificationsCount(Boolean(user));
  const [logoutLoading, setLogoutLoading] = useState(false);

  const handleLogout = async () => {
    setLogoutLoading(true);
    try {
      await http.POST("/auth/logout");
      setUser(null);
      navigate("/auth/login");
    } catch {
      setUser(null);
      navigate("/auth/login");
    } finally {
      setLogoutLoading(false);
    }
  };

  if (logoutLoading) {
    return (
      <Group justify="flex-end">
        <Center w={36} h={36}>
          <Loader size="xs" />
        </Center>
      </Group>
    );
  }

  if (isLoading && propUser === undefined && sessionUser === null) {
    return (
      <Group justify="flex-end">
        <Skeleton circle height={36} />
      </Group>
    );
  }

  if (user) {
    return (
      <Group justify="flex-end" wrap="nowrap" gap="xs">
        <Indicator
          disabled={unreadCount === 0}
          label={unreadCount > 99 ? "99+" : unreadCount}
          size={16}
          offset={4}
          color="red"
          withBorder
        >
          <ActionIcon
            component={Link}
            to="/notifications"
            variant="subtle"
            color="gray"
            size={36}
            radius="xl"
            aria-label="Уведомления"
          >
            <IconBell size={20} />
          </ActionIcon>
        </Indicator>

        <Menu
          shadow="md"
          width={220}
          position="bottom-end"
          transitionProps={{transition: "pop-top-right"}}
        >
          <Menu.Target>
            <Avatar
              src={userAvatarUrl(user.username, user.img_id)}
              color={APP_COLORS.users}
              size={36}
              style={{cursor: "pointer"}}
            >
              <IconUser size={20} />
            </Avatar>
          </Menu.Target>

          <Menu.Dropdown>
            <Menu.Item
              component={Link}
              to={userProfilePath(user.username)}
              leftSection={<IconUser size={16} />}
            >
              Профиль
            </Menu.Item>

            <Menu.Item
              component={Link}
              to="/notifications"
              leftSection={<IconBell size={16} />}
              rightSection={
                unreadCount > 0 ? (
                  <Badge size="xs" color="red" circle>
                    {unreadCount > 99 ? "99+" : unreadCount}
                  </Badge>
                ) : null
              }
            >
              Уведомления
            </Menu.Item>

            <Menu.Item
              component={Link}
              to="/orgs"
              leftSection={<IconBuilding size={16} />}
            >
              Организации
            </Menu.Item>

            <Menu.Item
              component={Link}
              to="/settings"
              leftSection={<IconSettings size={16} />}
            >
              Настройки
            </Menu.Item>

            <Menu.Divider />

            <Menu.Item
              color="red"
              onClick={handleLogout}
              leftSection={<IconLogout size={16} />}
            >
              Выйти
            </Menu.Item>
          </Menu.Dropdown>
        </Menu>
      </Group>
    );
  }

  return (
    <Group justify="flex-end">
      <Button
        component={Link}
        to={loginPath(pathname)}
        variant="filled"
        color={APP_COLORS.actions.primary}
        size="sm"
      >
        Войти
      </Button>
    </Group>
  );
};
