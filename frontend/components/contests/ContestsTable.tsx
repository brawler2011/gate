import {Box, Table, Text, Tooltip} from "@mantine/core";
import {useEffect, useState} from "react";
import {useNavigate} from "react-router-dom";

import {formatRemaining, getContestPhaseColor, getContestTimerState} from "@/components/contests/ContestTimer";
import classes from "@/components/shared/DataTable.module.css";

import type {ContestModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type ContestsTableProps = {
  contests: ContestModel[];
};

const formatDateTime = (iso: string): string =>
  new Date(iso).toLocaleString("ru-RU", {dateStyle: "medium", timeStyle: "short"});

export const ContestsTable = ({contests}: ContestsTableProps): ReactNode => {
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

  const dotColors = {
    gray: "var(--gate-text-muted)",
    yellow: "var(--mantine-color-yellow-5)",
    green: "var(--mantine-color-green-5)",
    violet: "var(--mantine-color-violet-5)",
  };

  const renderStatus = (contest: ContestModel): ReactNode => {
    const timer = getContestTimerState(contest.start_time, contest.end_time, null, now);
    if (timer) {
      const prefix = timer.kind === "upcoming" ? "Через" : "Идёт ·";
      const tooltip = `${timer.kind === "upcoming" ? "Начало" : "Окончание"}: ${formatDateTime(timer.targetTime)}`;
      const color = getContestPhaseColor(timer);
      return (
        <Tooltip label={tooltip} withArrow>
          <Text
            className={classes.metaCell}
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 6,
              whiteSpace: "nowrap",
              color: "var(--gate-text-primary)",
              fontVariantNumeric: "tabular-nums",
            }}
          >
            <Box
              component="span"
              style={{
                width: 6,
                height: 6,
                borderRadius: "50%",
                backgroundColor: dotColors[color],
                flexShrink: 0,
              }}
            />
            {prefix} {formatRemaining(timer.remainingMs)}
          </Text>
        </Tooltip>
      );
    }

    const endMs = contest.end_time ? Date.parse(contest.end_time) : null;
    if (endMs !== null && Number.isFinite(endMs) && endMs <= now) {
      return (
        <Tooltip label={`Завершён: ${formatDateTime(contest.end_time!)}`} withArrow>
          <Text className={classes.metaCell}>Завершён</Text>
        </Tooltip>
      );
    }

    const startMs = contest.start_time ? Date.parse(contest.start_time) : null;
    if (startMs === null || !Number.isFinite(startMs)) {
      return (
        <Text
          className={classes.metaCell}
          style={{display: "inline-flex", alignItems: "center", gap: 6, whiteSpace: "nowrap"}}
        >
          <Box
            component="span"
            style={{
              width: 6,
              height: 6,
              borderRadius: "50%",
              backgroundColor: "var(--gate-text-muted)",
              flexShrink: 0,
            }}
          />
          Не начался
        </Text>
      );
    }

    return (
      <Text
        className={classes.metaCell}
        style={{display: "inline-flex", alignItems: "center", gap: 6, whiteSpace: "nowrap"}}
      >
        <Box
          component="span"
          style={{
            width: 6,
            height: 6,
            borderRadius: "50%",
            backgroundColor: "var(--mantine-color-green-5)",
            flexShrink: 0,
          }}
        />
        Идёт
      </Text>
    );
  };

  return (
    <Box className={classes.tableContainer}>
      <Table className={classes.table}>
        <Table.Thead className={classes.thead}>
          <Table.Tr>
            <Table.Th style={{width: "40%"}}>Название</Table.Th>
            <Table.Th style={{width: "24%"}}>Статус</Table.Th>
            <Table.Th style={{width: "11%"}}>Участники</Table.Th>
            <Table.Th style={{width: "11%"}}>Задачи</Table.Th>
            <Table.Th style={{width: "14%"}}>Дата создания</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody className={`${classes.tbody} ${classes.tbodyClickable}`}>
          {contests.map((contest: ContestModel) => (
            <Table.Tr
              key={contest.id}
              onClick={() => navigate(`/${contest.organization_login}/${contest.login}`)}
            >
              <Table.Td>
                <Text className={classes.titleCell} lineClamp={1}>
                  {contest.title}
                </Text>
              </Table.Td>
              <Table.Td>{renderStatus(contest)}</Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>0</Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>0</Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>
                  {new Date(contest.created_at).toLocaleDateString("ru-RU")}
                </Text>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Box>
  );
};
