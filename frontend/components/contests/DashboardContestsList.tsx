import {Group, Stack, Text, Title, Badge, Card, ThemeIcon, Tooltip} from "@mantine/core";
import {IconTrophy, IconChevronRight} from "@tabler/icons-react";
import {useEffect, useState} from "react";
import {useNavigate} from "react-router-dom";

import {formatRemaining, getContestPhaseColor, getContestTimerState} from "@/components/contests/ContestTimer";

import type {ContestModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type DashboardContestsListProps = {
  contests: ContestModel[];
};

const formatDateTime = (iso: string): string =>
  new Date(iso).toLocaleString("ru-RU", {dateStyle: "medium", timeStyle: "short"});

export const DashboardContestsList = ({contests}: DashboardContestsListProps): ReactNode => {
  const navigate = useNavigate();
  const [now, setNow] = useState(() => Date.now());

  const hasCountdown = contests.some((contest) => {
    const timer = getContestTimerState(contest.start_time, contest.end_time, null, now);
    return timer !== null;
  });

  useEffect(() => {
    if (!hasCountdown) {
      return;
    }
    const interval = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(interval);
  }, [hasCountdown]);

  if (contests.length === 0) {
    return (
      <Card withBorder radius="md" p="xl" style={{textAlign: "center"}}>
        <Text c="dimmed" size="sm">
          Пока нет доступных контестов
        </Text>
      </Card>
    );
  }

  return (
    <Stack gap="sm">
      {contests.map((contest) => {
        const timer = getContestTimerState(contest.start_time, contest.end_time, null, now);
        const startMs = contest.start_time ? Date.parse(contest.start_time) : null;
        const started = startMs !== null && Number.isFinite(startMs) && startMs <= now;
        const endMs = contest.end_time ? Date.parse(contest.end_time) : null;
        const ended = endMs !== null && Number.isFinite(endMs) && endMs <= now;
        const color = getContestPhaseColor(timer, ended || !started);
        let statusLabel = "Не начался";
        if (ended) {
          statusLabel = "Завершён";
        } else if (started) {
          statusLabel = "Идёт";
        }
        if (timer) {
          statusLabel = `${timer.kind === "upcoming" ? "Через" : "Идёт ·"} ${formatRemaining(timer.remainingMs)}`;
        }
        const statusTooltip = timer
          ? `${timer.kind === "upcoming" ? "Начало" : "Окончание"}: ${formatDateTime(timer.targetTime)}`
          : "";

        return (
          <Card
            key={contest.id}
            withBorder
            radius="md"
            p="md"
            style={{
              cursor: "pointer",
              transition: "background-color 0.15s ease, border-color 0.15s ease",
            }}
            onClick={() => navigate(`/${contest.organization_login}/${contest.login}`)}
            onMouseEnter={(e) => {
              const el = e.currentTarget;
              el.style.backgroundColor = "var(--gate-bg-hover)";
              el.style.borderColor = "var(--gate-border-table-header)";
            }}
            onMouseLeave={(e) => {
              const el = e.currentTarget;
              el.style.backgroundColor = "";
              el.style.borderColor = "";
            }}
          >
            <Group justify="space-between" align="center" wrap="nowrap">
              <Group gap="md" style={{flex: 1, minWidth: 0}}>
                <ThemeIcon
                  variant="light"
                  size="xl"
                  radius="md"
                  color={color}
                >
                  <IconTrophy size={20} />
                </ThemeIcon>

                <Stack gap={2} style={{flex: 1, minWidth: 0}}>
                  <Text size="xs" c="dimmed" fw={500} lineClamp={1}>
                    {contest.organization_login}
                  </Text>
                  <Title order={4} size="md" fw={600} lineClamp={1}>
                    {contest.title}
                  </Title>
                </Stack>
              </Group>

              <Group gap="xs" style={{flexShrink: 0}}>
                {contest.permissions.manage && (
                  <Badge size="sm" variant="light" color="teal">
                    Модератор
                  </Badge>
                )}
                <Tooltip label={statusTooltip} disabled={!statusTooltip} withArrow>
                  <Badge
                    size="sm"
                    variant="filled"
                    color={color}
                    style={{fontVariantNumeric: "tabular-nums"}}
                  >
                    {statusLabel}
                  </Badge>
                </Tooltip>
                <IconChevronRight size={18} style={{opacity: 0.3}} />
              </Group>
            </Group>
          </Card>
        );
      })}
    </Stack>
  );
};
