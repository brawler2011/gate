import {ActionIcon, Anchor, Avatar, Badge, Burger, Button, Center, Divider, Drawer, Group, Image, Indicator, Loader, Menu, ScrollArea, Skeleton, Stack, Title, useComputedColorScheme, useMantineColorScheme} from "@mantine/core";
import {useDisclosure} from "@mantine/hooks";
import {IconBell, IconBuilding, IconLogout, IconMoon, IconSettings, IconSun, IconUser} from "@tabler/icons-react";
import cx from "clsx";
import {useState, type ReactNode} from "react";
import {useLocation, useNavigate, Link} from "react-router-dom";

import logoUrl from "@/assets/gate_logo.svg?no-inline";
import {AdaptiveTabs, type AdaptiveTabItem} from "@/components/shared/AdaptiveTabs";
import NextImage from "@/components/shared/Image";
import {useSession} from "@/contexts/SessionContext";
import {useUnreadNotificationsCount} from "@/hooks/useUnreadNotificationsCount";
import {api} from "@/lib/api";
import {APP_COLORS} from "@/lib/theme/colors";

import classes from "./Header.module.css";
import {LogoutLink} from "./LogoutLink";

import type {UserModel} from "@/contracts/core/v1/schema";

export type HeaderOrganization = {
  id: string;
  login?: string;
  name: string;
};

export type HeaderContest = {
  id: string;
  login?: string;
  title: string;
};

export type HeaderProblem = {
  id: string;
  title: string;
};

const Profile = ({user: propUser}: { user?: UserModel | null }) => {
  const {pathname} = useLocation();
  const navigate = useNavigate();
  const {user: sessionUser, setUser, isLoading} = useSession();
  const user = propUser !== undefined ? propUser : sessionUser;
  const {unreadCount} = useUnreadNotificationsCount(Boolean(user));
  const [logoutLoading, setLogoutLoading] = useState(false);

  const getReturnUrl = () => {
    if (!pathname || pathname === "/" || pathname.startsWith("/auth")) {
      return null;
    }
    return pathname;
  };
  const returnUrl = getReturnUrl();
  const returnTo = returnUrl
    ? `?return_to=${encodeURIComponent(returnUrl)}`
    : "";

  const handleLogout = async () => {
    setLogoutLoading(true);
    try {
      await api.POST("/auth/logout");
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
              to={`/@${user.username}`}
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
        to={`/auth/login${returnTo}`}
        variant="filled"
        color={APP_COLORS.actions.primary}
        size="sm"
      >
        Войти
      </Button>
    </Group>
  );
};

export type HeaderProps = {
  user?: UserModel | null;
  secondaryNav?: ReactNode;
  secondaryNavItems?: AdaptiveTabItem[];
  organization?: HeaderOrganization;
  contest?: HeaderContest;
  problem?: HeaderProblem;
};

export const Header = ({
  user: propUser,
  secondaryNav,
  secondaryNavItems,
  organization,
  contest,
  problem,
}: HeaderProps): ReactNode => {
  const [drawerOpened, {toggle: toggleDrawer, close: closeDrawer}] =
    useDisclosure(false);
  const {pathname} = useLocation();
  const {user: sessionUser} = useSession();
  const user = propUser !== undefined ? propUser : sessionUser;

  const getReturnUrlDrawer = () => {
    if (!pathname || pathname === "/" || pathname.startsWith("/auth")) {
      return null;
    }
    return pathname;
  };
  const returnUrl = getReturnUrlDrawer();
  const returnTo = returnUrl
    ? `?return_to=${encodeURIComponent(returnUrl)}`
    : "";

  const {setColorScheme} = useMantineColorScheme();
  const computedColorScheme = useComputedColorScheme("dark", {
    getInitialValueInEffect: true,
  });
  const {unreadCount} = useUnreadNotificationsCount(Boolean(user));

  const hasSecondaryNav = Boolean(secondaryNav || (secondaryNavItems && secondaryNavItems.length > 0));
  const hasChildCrumb = Boolean(organization && (contest || problem));

  return (
    <>
      <div
        className={cx(
          classes.header,
          hasSecondaryNav && classes.headerWithSecondaryNav,
        )}
      >
        <div className={classes.headerTop}>
          <Group
            h="100%"
            maw="var(--gate-header-max, 100%)"
            mx="auto"
            wrap="nowrap"
            justify="space-between"
            style={{flex: 1, position: "relative"}}
          >
            <Group
              justify="flex-start"
              h="100%"
              wrap="nowrap"
              className={classes.leftSection}
              gap="xs"
            >
              <Burger
                opened={drawerOpened}
                onClick={toggleDrawer}
                hiddenFrom="sm"
              />
              <Group gap={6} wrap="nowrap" className={classes.brandingGroup}>
                <Link to="/" className={classes.logoLink}>
                  <Image
                    component={NextImage}
                    src={logoUrl}
                    alt="Gate logo"
                    width={40}
                    height={40}
                    priority
                    className={classes.logoImage}
                  />
                </Link>

                {organization ? (
                  <>
                    <Link
                      to={`/${organization.login || organization.id}`}
                      className={cx(
                        classes.brandTitleLink,
                        hasChildCrumb && classes.hideOnMobileCrumb,
                      )}
                      title={organization.name}
                    >
                      <Title order={1} className={classes.brandTitleText}>
                        {organization.name}
                      </Title>
                    </Link>

                    {contest && (
                      <div className={classes.organizationCrumb}>
                        <span
                          className={cx(
                            classes.organizationSlash,
                            classes.hideOnMobileCrumb,
                          )}
                        >
                          /
                        </span>
                        <Link
                          to={`/${organization.login || organization.id}/${contest.login || contest.id}`}
                          className={classes.organizationLink}
                          title={contest.title}
                        >
                          {contest.title}
                        </Link>
                      </div>
                    )}
                    {!contest && problem && (
                      <div className={classes.organizationCrumb}>
                        <span
                          className={cx(
                            classes.organizationSlash,
                            classes.hideOnMobileCrumb,
                          )}
                        >
                          /
                        </span>
                        <Link
                          to={`/${organization.login || organization.id}/problems/${problem.id}`}
                          className={classes.organizationLink}
                          title={problem.title}
                        >
                          {problem.title}
                        </Link>
                      </div>
                    )}
                  </>
                ) : (
                  <Link to="/" className={classes.brandTitleLink}>
                    <Title order={1} className={classes.brandTitleText}>
                      Gate
                    </Title>
                  </Link>
                )}
              </Group>
            </Group>

            <Group
              justify="flex-end"
              h="100%"
              wrap="nowrap"
              gap="xs"
              className={classes.rightSection}
            >
              {user?.role === "admin" && (
                <Button
                  component={Link}
                  to="/admin"
                  variant="default"
                  size="xs"
                  visibleFrom="sm"
                >
                  Админ
                </Button>
              )}
              <ActionIcon
                onClick={() =>
                  setColorScheme(
                    computedColorScheme === "light" ? "dark" : "light",
                  )
                }
                variant="subtle"
                color="gray"
                size={36}
                radius="xl"
                visibleFrom="sm"
                aria-label="Toggle color scheme"
              >
                <IconSun
                  className={cx(classes.icon, classes.light)}
                  size={20}
                />
                <IconMoon
                  className={cx(classes.icon, classes.dark)}
                  size={20}
                />
              </ActionIcon>
              <Profile user={user} />
            </Group>
          </Group>
        </div>

        {(() => {
          if (secondaryNav) {
            return (
              <div className={classes.secondaryNavSection}>{secondaryNav}</div>
            );
          }
          if (secondaryNavItems && secondaryNavItems.length > 0) {
            return (
              <div className={classes.secondaryNavSection}>
                <AdaptiveTabs items={secondaryNavItems} />
              </div>
            );
          }
          return null;
        })()}
      </div>

      <Drawer
        opened={drawerOpened}
        onClose={closeDrawer}
        size="100%"
        hiddenFrom="sm"
        zIndex={1000000}
      >
        <ScrollArea h="calc(100vh - 80px)" mx="-md">
          <Stack gap="xs" p="md">
            {organization && (
              <Anchor
                component={Link}
                to={`/${organization.login || organization.id}`}
                className={classes.link}
                underline="never"
                onClick={closeDrawer}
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
                onClick={closeDrawer}
              >
                Администрирование
              </Anchor>
            )}

            <Divider my="sm" />

            <Group justify="space-between" align="center">
              <span style={{fontWeight: 600}}>Тема оформления</span>
              <ActionIcon
                onClick={() =>
                  setColorScheme(
                    computedColorScheme === "light" ? "dark" : "light",
                  )
                }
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
                  to={`/@${user.username}`}
                  variant="light"
                  color={APP_COLORS.users}
                  leftSection={<IconUser size={20} />}
                  fullWidth
                  onClick={closeDrawer}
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
                  onClick={closeDrawer}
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
                  onClick={closeDrawer}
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
                  onClick={closeDrawer}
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
                to={`/auth/login${returnTo}`}
                variant="filled"
                color={APP_COLORS.actions.primary}
                fullWidth
                onClick={closeDrawer}
              >
                Войти
              </Button>
            )}
          </Stack>
        </ScrollArea>
      </Drawer>
    </>
  );
};
