import {Tooltip} from "@mantine/core";
import {IconClock} from "@tabler/icons-react";
import {useEffect, useState, type ReactNode} from "react";

import classes from "./ContestTimer.module.css";

const SOON_THRESHOLD_MS = 15 * 60 * 1000;

export type ContestPhaseColor = "gray" | "yellow" | "green" | "violet";

export type ContestTimerState =
  | {kind: "virtual"; remainingMs: number; targetTime: string}
  | {kind: "upcoming"; remainingMs: number; targetTime: string}
  | {kind: "running"; remainingMs: number; targetTime: string}
  | null;

export const getContestPhaseColor = (
  state: ContestTimerState,
  ended = false,
): ContestPhaseColor => {
  if (!state) {
    return ended ? "gray" : "green";
  }
  switch (state.kind) {
    case "virtual":
      return state.remainingMs <= SOON_THRESHOLD_MS ? "yellow" : "violet";
    case "upcoming":
      return state.remainingMs <= SOON_THRESHOLD_MS ? "yellow" : "gray";
    case "running":
      return state.remainingMs <= SOON_THRESHOLD_MS ? "yellow" : "green";
  }
};

const parseTimestamp = (value?: string | null): number | null => {
  if (!value) {
    return null;
  }
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : null;
};

export const getContestTimerState = (
  startTime: string | null | undefined,
  endTime: string | null | undefined,
  virtualEndsAt: string | null | undefined,
  now: number,
): ContestTimerState => {
  const virtualEndMs = parseTimestamp(virtualEndsAt);
  if (virtualEndMs !== null && virtualEndMs > now) {
    return {kind: "virtual", remainingMs: virtualEndMs - now, targetTime: virtualEndsAt!};
  }

  const startMs = parseTimestamp(startTime);
  if (startMs === null) {
    return null;
  }
  if (startMs > now) {
    return {kind: "upcoming", remainingMs: startMs - now, targetTime: startTime!};
  }

  const endMs = parseTimestamp(endTime);
  if (endMs !== null && endMs > now) {
    return {kind: "running", remainingMs: endMs - now, targetTime: endTime!};
  }

  return null;
};

export const formatRemaining = (ms: number): string => {
  const totalSeconds = Math.max(0, Math.ceil(ms / 1000));
  const days = Math.floor(totalSeconds / 86400);
  const hours = Math.floor((totalSeconds % 86400) / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  const pad = (n: number) => n.toString().padStart(2, "0");
  const hms = `${pad(hours)}:${pad(minutes)}:${pad(seconds)}`;
  return days > 0 ? `${days}д ${hms}` : hms;
};

const formatDateTime = (iso: string): string =>
  new Date(iso).toLocaleString("ru-RU", {dateStyle: "medium", timeStyle: "short"});

export type ContestTimerProps = {
  startTime?: string | null;
  endTime?: string | null;
  virtualEndsAt?: string | null;
};

export const ContestTimer = ({
  startTime,
  endTime,
  virtualEndsAt,
}: ContestTimerProps): ReactNode => {
  const [now, setNow] = useState(() => Date.now());
  const state = getContestTimerState(startTime, endTime, virtualEndsAt, now);
  const active = state !== null;

  useEffect(() => {
    setNow(Date.now());
    if (!active) {
      return;
    }
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [active, startTime, endTime, virtualEndsAt]);

  if (!state) {
    return null;
  }

  const color = getContestPhaseColor(state);
  let tooltip = "";

  switch (state.kind) {
    case "virtual":
      tooltip = `Виртуальное участие · до ${formatDateTime(state.targetTime)}`;
      break;
    case "upcoming":
      tooltip = `До начала · ${formatDateTime(state.targetTime)}`;
      break;
    case "running":
      tooltip = `До конца · ${formatDateTime(state.targetTime)}`;
      break;
  }

  return (
    <Tooltip label={tooltip} withArrow position="bottom-end">
      <div className={classes.timer} data-color={color} aria-label={tooltip}>
        <IconClock size={15} className={classes.icon} />
        <span className={classes.value}>{formatRemaining(state.remainingMs)}</span>
      </div>
    </Tooltip>
  );
};
