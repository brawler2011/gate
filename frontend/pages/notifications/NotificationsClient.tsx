import {ActionIcon, Badge, Button, Card, Center, Container, Group, Loader, Pagination, SegmentedControl, Stack, Text, Title, Tooltip} from "@mantine/core";
import {notifications as mantineNotifications} from "@mantine/notifications";
import {IconBell, IconBuilding, IconCheck, IconChecks, IconExternalLink, IconTrophy, IconX} from "@tabler/icons-react";
import {useCallback, useEffect, useState, type ReactNode} from "react";
import {Link} from "react-router-dom";

import {dispatchNotificationsUpdated} from "@/hooks/useUnreadNotificationsCount";
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";
import {APP_COLORS} from "@/lib/theme/colors";

import type {NotificationModel, PaginationModel} from "@/contracts/core/v1/schema";

const formatRelativeTime = (dateStr: string): string => {
  const date = new Date(dateStr);
  const now = new Date();
  const diffSec = Math.floor((now.getTime() - date.getTime()) / 1000);

  if (diffSec < 60) {
    return "только что";
  }
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) {
    return `${diffMin} мин. назад`;
  }
  const diffHours = Math.floor(diffMin / 60);
  if (diffHours < 24) {
    return `${diffHours} ч. назад`;
  }
  const diffDays = Math.floor(diffHours / 24);
  if (diffDays < 30) {
    return `${diffDays} дн. назад`;
  }
  return date.toLocaleDateString("ru-RU", {day: "numeric", month: "short"});
};

const getNotificationAction = ({type, data}: NotificationModel) => {
  if (!data || data.resolved === true) {
    return null;
  }

  const {invitation_id, request_id, organization_login, contest_id} = data;
  if (type === "org_invitation" || type === "contest_invitation") {
    if (typeof invitation_id !== "string" || !invitation_id) {
      return null;
    }
    return {
      invitation: true,
      success: type === "contest_invitation"
        ? `Вы участник контеста ${data.contest_title || ""}`
        : `Вы вступили в организацию ${data.organization_name || ""}`,
      patch: (approve: boolean) => http.PATCH("/invitations/{id}", {
        params: {path: {id: invitation_id}},
        body: {status: approve ? "accepted" : "declined"},
      }),
    };
  }

  if (typeof request_id !== "string" || !request_id) {
    return null;
  }
  if (type === "org_join_request" && typeof organization_login === "string" && organization_login) {
    return {
      invitation: false,
      success: "Заявка одобрена",
      patch: (approve: boolean) => http.PATCH("/organizations/{login}/requests/{id}", {
        params: {path: {login: organization_login, id: request_id}},
        body: approve ? {status: "approved", role: "member"} : {status: "rejected"},
      }),
    };
  }
  if (type === "contest_join_request" && typeof contest_id === "string" && contest_id) {
    return {
      invitation: false,
      success: "Заявка на участие одобрена",
      patch: (approve: boolean) => http.PATCH("/contests/{contest_id}/requests/{id}", {
        params: {path: {contest_id, id: request_id}},
        body: {status: approve ? "approved" : "rejected"},
      }),
    };
  }
  return null;
};

export const NotificationsClient = (): ReactNode => {
  const [tab, setTab] = useState<"all" | "unread">("all");
  const [page, setPage] = useState<number>(1);
  const [loading, setLoading] = useState<boolean>(true);
  const [items, setItems] = useState<NotificationModel[]>([]);
  const [pagination, setPagination] = useState<PaginationModel>({
    page_size: 50, total_items: 0, page: 1, total_pages: 0,
  });
  const [markingAll, setMarkingAll] = useState<boolean>(false);
  const [actionLoadingId, setActionLoadingId] = useState<string | null>(null);

  const fetchNotifications = useCallback(async () => {
    setLoading(true);
    const {data, error} = await http.GET("/notifications", {
      params: {
        query: {
          page,
          pageSize: 20,
          unread_only: tab === "unread",
        },
      },
    });
    setLoading(false);
    if (!error && data) {
      setItems(data.notifications);
      setPagination(data.pagination);
    }
  }, [page, tab]);

  useEffect(() => {
    fetchNotifications();
  }, [fetchNotifications]);

  const handleMarkAsRead = async (id: string) => {
    setActionLoadingId(id);
    const {error} = await http.POST("/notifications/{id}/read", {
      params: {path: {id}},
    });
    setActionLoadingId(null);
    if (!error) {
      setItems((prev) =>
        prev.map((n) => (n.id === id ? {...n, is_read: true} : n)),
      );
      dispatchNotificationsUpdated();
    }
  };

  const handleMarkAllAsRead = async () => {
    setMarkingAll(true);
    const {error} = await http.POST("/notifications/read-all");
    setMarkingAll(false);
    if (!error) {
      setItems((prev) => prev.map((n) => ({...n, is_read: true})));
      dispatchNotificationsUpdated();
      mantineNotifications.show({
        color: "green",
        message: "Все уведомления отмечены как прочитанные",
      });
    }
  };

  const handleAction = async (
    id: string,
    action: NonNullable<ReturnType<typeof getNotificationAction>>,
    approve: boolean,
  ) => {
    setActionLoadingId(id);
    const {error} = await action.patch(approve);
    setActionLoadingId(null);

    if (error) {
      const acceptError = action.invitation ? "Не удалось принять приглашение" : "Не удалось одобрить заявку";
      const rejectError = action.invitation ? "Не удалось отклонить приглашение" : "Не удалось отклонить заявку";
      mantineNotifications.show({color: "red", message: problemMessage(error, approve ? acceptError : rejectError)});
      return;
    }

    const declined = action.invitation ? "Приглашение отклонено" : "Заявка отклонена";
    mantineNotifications.show({
      color: approve ? "green" : "blue",
      message: approve ? action.success : declined,
    });
    await handleMarkAsRead(id);
    fetchNotifications();
  };

  const getNotificationIcon = (type: string) => {
    if (type.startsWith("org_")) {
      return <IconBuilding size={20} color="var(--mantine-color-blue-6)" />;
    }
    if (type.startsWith("contest_")) {
      return <IconTrophy size={20} color="var(--mantine-color-orange-6)" />;
    }
    return <IconBell size={20} color="var(--mantine-color-gray-6)" />;
  };

  const emptyMessage = tab === "unread"
    ? "Нет новых непрочитанных уведомлений"
    : "У вас пока нет уведомлений";

  return (
    <Container size="md" pb="xl">
      <Stack gap="lg">
        <Group justify="space-between" align="center" wrap="wrap">
          <Group gap="xs">
            <Title order={2}>Уведомления</Title>
          </Group>
          <Group gap="sm">
            <SegmentedControl
              value={tab}
              onChange={(val) => {
                setTab(val as "all" | "unread");
                setPage(1);
              }}
              data={[
                {label: "Все", value: "all"},
                {label: "Непрочитанные", value: "unread"},
              ]}
              size="sm"
            />
            <Button
              variant="light"
              color="gray"
              size="sm"
              leftSection={<IconChecks size={16} />}
              onClick={handleMarkAllAsRead}
              loading={markingAll}
            >
              Прочитать все
            </Button>
          </Group>
        </Group>

        {loading && (
          <Center py="xl">
            <Loader size="md" />
          </Center>
        )}

        {!loading && items.length === 0 && (
          <Center py={60}>
            <Stack align="center" gap="xs">
              <IconBell size={48} stroke={1.5} color="var(--mantine-color-dimmed)" />
              <Text c="dimmed" size="lg">
                {emptyMessage}
              </Text>
            </Stack>
          </Center>
        )}

        {!loading && items.length > 0 && (
          <Stack gap="sm">
            {items.map((notif) => {
              const {data} = notif;
              const action = getNotificationAction(notif);
              const isActing = actionLoadingId === notif.id;

              return (
                <Card
                  key={notif.id}
                  withBorder
                  padding="md"
                  radius="md"
                  style={{
                    backgroundColor: notif.is_read
                      ? undefined
                      : "var(--gate-bg-surface)",
                    borderLeft: notif.is_read
                      ? undefined
                      : "3px solid var(--gate-accent)",
                    transition: "all 0.15s ease",
                  }}
                >
                  <Group justify="space-between" align="flex-start" wrap="nowrap" gap="md">
                    <Group align="flex-start" gap="md" style={{flex: 1, minWidth: 0}}>
                      <Center
                        w={36}
                        h={36}
                        style={{
                          borderRadius: "50%",
                          backgroundColor: "var(--gate-bg-surface-subtle)",
                          flexShrink: 0,
                        }}
                      >
                        {getNotificationIcon(notif.type)}
                      </Center>
                      <Stack gap={4} style={{flex: 1, minWidth: 0}}>
                        <Group gap="xs" align="center" wrap="wrap">
                          <Text fw={600} size="sm">
                            {notif.title}
                          </Text>
                          {!notif.is_read && (
                            <Badge size="xs" color="blue" variant="filled">
                              Новое
                            </Badge>
                          )}
                          <Text size="xs" c="dimmed">
                            {formatRelativeTime(notif.created_at)}
                          </Text>
                        </Group>
                        <Text size="sm" c="dimmed" style={{wordBreak: "break-word"}}>
                          {notif.body}
                        </Text>

                        <Group gap="xs" mt="xs" wrap="wrap">
                          {data?.resolved === true && <Badge color="gray" variant="light">Обработано</Badge>}
                          {action && (
                            <>
                              <Button
                                size="xs"
                                color="green"
                                variant="filled"
                                leftSection={<IconCheck size={14} />}
                                onClick={() => handleAction(notif.id, action, true)}
                                loading={isActing}
                              >
                                {action.invitation ? "Принять" : "Одобрить"}
                              </Button>
                              <Button
                                size="xs"
                                color="red"
                                variant="light"
                                leftSection={<IconX size={14} />}
                                onClick={() => handleAction(notif.id, action, false)}
                                loading={isActing}
                              >
                                Отклонить
                              </Button>
                            </>
                          )}

                          {notif.link && (
                            <Button
                              component={Link}
                              to={notif.type === "org_join_request" && typeof data?.organization_login === "string"
                                ? `/${data.organization_login}/members` : notif.link}
                              size="xs"
                              variant="subtle"
                              color="blue"
                              rightSection={<IconExternalLink size={14} />}
                              onClick={() => {
                                if (!notif.is_read) {
                                  handleMarkAsRead(notif.id);
                                }
                              }}
                            >
                              Перейти
                            </Button>
                          )}
                        </Group>
                      </Stack>
                    </Group>

                    {!notif.is_read && (
                      <Tooltip label="Отметить как прочитанное">
                        <ActionIcon
                          variant="subtle"
                          color="gray"
                          size="sm"
                          onClick={() => handleMarkAsRead(notif.id)}
                          loading={isActing}
                        >
                          <IconCheck size={16} />
                        </ActionIcon>
                      </Tooltip>
                    )}
                  </Group>
                </Card>
              );
            })}
          </Stack>
        )}

        {pagination.total_pages > 1 && (
          <Center mt="md">
            <Pagination
              value={page}
              onChange={setPage}
              total={pagination.total_pages}
              color={APP_COLORS.actions.primary}
            />
          </Center>
        )}
      </Stack>
    </Container>
  );
};
