import {ActionIcon, Avatar, Badge, Group, Paper, Stack, Text, Title, Tooltip} from "@mantine/core";
import {IconCalendar, IconSettings} from "@tabler/icons-react";
import {Link} from "react-router-dom";

import {userAvatarUrl} from "@/lib/routes";
import {APP_COLORS} from "@/lib/theme/colors";

import type {ReactNode} from "react";

const ROLE_LABELS: Record<string, {label: string; color: string}> = {
  admin: {label: "Администратор", color: APP_COLORS.admin},
  moderator: {label: "Модератор", color: "blue"},
};

type ProfileHeaderProps = {
  username: string;
  role: string;
  imgId?: string | null;
  createdAt?: string;
  expiresAt?: string | null;
  claimedAt?: string | null;
  isOwnProfile?: boolean;
};

export const ProfileHeader = (props: ProfileHeaderProps): ReactNode => {
  const roleKey = props.role?.toLowerCase() ?? "";
  const roleMeta = roleKey && roleKey !== "user" ? ROLE_LABELS[roleKey] ?? {label: props.role, color: "gray"} : null;
  const initials = props.username?.[0]?.toUpperCase() ?? "?";
  const avatarSrc = userAvatarUrl(props.username, props.imgId);

  const isExpired = props.expiresAt ? new Date(props.expiresAt) < new Date() : false;

  return (
    <Paper withBorder p="xl" radius="md" pos="relative">
      {props.isOwnProfile && (
        <Tooltip label="Настройки" withArrow>
          <ActionIcon
            component={Link}
            to="/settings"
            variant="subtle"
            color="gray"
            size="lg"
            radius="md"
            aria-label="Настройки"
            pos="absolute"
            top={12}
            right={12}
          >
            <IconSettings size={18} />
          </ActionIcon>
        </Tooltip>
      )}

      <Group align="center" gap="lg" wrap="wrap" pr={props.isOwnProfile ? 36 : 0}>
        <Avatar src={avatarSrc} size={80} radius="xl" color={APP_COLORS.users}>
          {initials}
        </Avatar>
        <Stack gap={6}>
          <Group gap="sm" align="center" wrap="wrap">
            <Title order={2} lh={1.2}>
              @{props.username}
            </Title>
            {roleMeta && (
              <Badge color={roleMeta.color} variant="light" size="md">
                {roleMeta.label}
              </Badge>
            )}
            {props.expiresAt && (
              <Badge color={isExpired ? "red" : "orange"} variant="light" size="md">
                {isExpired
                  ? `Срок истёк (${new Date(props.expiresAt).toLocaleDateString("ru-RU")})`
                  : `Временный (до ${new Date(props.expiresAt).toLocaleDateString("ru-RU")})`}
              </Badge>
            )}
            {props.claimedAt && (
              <Badge color="teal" variant="light" size="md">
                Привязан к профилю
              </Badge>
            )}
          </Group>
          {props.createdAt && (
            <Group gap={6} align="center">
              <IconCalendar size={15} style={{color: "var(--mantine-color-dimmed)"}} />
              <Text size="sm" c="dimmed">
                На платформе с{" "}
                {new Date(props.createdAt).toLocaleDateString("ru-RU", {
                  day: "2-digit",
                  month: "long",
                  year: "numeric",
                })}
              </Text>
            </Group>
          )}
        </Stack>
      </Group>
    </Paper>
  );
};
