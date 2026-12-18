import {ActionIcon, Burger, Button, Group, Image, Title, useComputedColorScheme, useMantineColorScheme} from "@mantine/core";
import {useDisclosure} from "@mantine/hooks";
import {IconMoon, IconSun} from "@tabler/icons-react";
import cx from "clsx";
import {Link} from "react-router-dom";

import logoUrl from "@/assets/gate_logo.svg?no-inline";
import {AdaptiveTabs, type AdaptiveTabItem} from "@/components/shared/AdaptiveTabs";
import NextImage from "@/components/shared/Image";
import {useSession} from "@/contexts/SessionContext";
import {useUnreadNotificationsCount} from "@/hooks/useUnreadNotificationsCount";
import {contestPath, orgPath, problemPath} from "@/lib/routes";

import classes from "./Header.module.css";
import {HeaderDrawer} from "./HeaderDrawer";
import {HeaderUserMenu} from "./HeaderUserMenu";

import type {UserModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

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
  const [drawerOpened, {toggle: toggleDrawer, close: closeDrawer}] = useDisclosure(false);
  const {user: sessionUser} = useSession();
  const user = propUser !== undefined ? propUser : sessionUser;

  const {setColorScheme} = useMantineColorScheme();
  const computedColorScheme = useComputedColorScheme("dark", {
    getInitialValueInEffect: false,
  });
  const toggleColorScheme = () => {
    setColorScheme(computedColorScheme === "light" ? "dark" : "light");
  };

  const {unreadCount} = useUnreadNotificationsCount(Boolean(user));
  const hasSecondaryNav = Boolean(secondaryNav || (secondaryNavItems && secondaryNavItems.length > 0));
  const hasChildCrumb = Boolean(organization && (contest || problem));
  let secondaryNavNode: ReactNode = null;
  if (secondaryNav) {
    secondaryNavNode = <div className={classes.secondaryNavSection}>{secondaryNav}</div>;
  } else if (secondaryNavItems && secondaryNavItems.length > 0) {
    secondaryNavNode = (
      <div className={classes.secondaryNavSection}>
        <AdaptiveTabs items={secondaryNavItems} />
      </div>
    );
  }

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
                      to={orgPath(organization)}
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
                        <span className={cx(classes.organizationSlash, classes.hideOnMobileCrumb)}>
                          /
                        </span>
                        <Link
                          to={contestPath(organization, contest)}
                          className={classes.organizationLink}
                          title={contest.title}
                        >
                          {contest.title}
                        </Link>
                      </div>
                    )}
                    {!contest && problem && (
                      <div className={classes.organizationCrumb}>
                        <span className={cx(classes.organizationSlash, classes.hideOnMobileCrumb)}>
                          /
                        </span>
                        <Link
                          to={problemPath(organization, problem.id)}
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
                onClick={toggleColorScheme}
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
              <HeaderUserMenu user={user} />
            </Group>
          </Group>
        </div>

        {secondaryNavNode}
      </div>

      <HeaderDrawer
        opened={drawerOpened}
        onClose={closeDrawer}
        user={user}
        organization={organization}
        unreadCount={unreadCount}
        onToggleColorScheme={toggleColorScheme}
      />
    </>
  );
};
