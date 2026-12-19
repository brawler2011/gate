import {describe, expect, it} from "bun:test";

import {formatRemaining, getContestPhaseColor, getContestTimerState} from "@/components/contests/ContestTimer";

const t = (iso: string) => Date.parse(iso);

describe("getContestTimerState", () => {
  it("prioritizes an active virtual run over official contest times", () => {
    const now = t("2026-12-19T12:00:00Z");
    const state = getContestTimerState(
      "2026-12-18T10:00:00Z",
      "2026-12-18T15:00:00Z",
      "2026-12-19T13:30:00Z",
      now,
    );
    expect(state).toEqual({
      kind: "virtual",
      remainingMs: 90 * 60 * 1000,
      targetTime: "2026-12-19T13:30:00Z",
    });
  });

  it("returns null when a virtual run and official contest have both finished", () => {
    const now = t("2026-12-19T14:00:00Z");
    const state = getContestTimerState(
      "2026-12-18T10:00:00Z",
      "2026-12-18T15:00:00Z",
      "2026-12-19T13:30:00Z",
      now,
    );
    expect(state).toBeNull();
  });

  it("transitions upcoming -> running -> null across contest boundaries", () => {
    const start = "2026-12-19T10:00:00Z";
    const end = "2026-12-19T15:00:00Z";

    expect(getContestTimerState(start, end, null, t("2026-12-19T09:59:00Z"))).toEqual({
      kind: "upcoming",
      remainingMs: 60 * 1000,
      targetTime: start,
    });

    expect(getContestTimerState(start, end, null, t("2026-12-19T10:00:00Z"))).toEqual({
      kind: "running",
      remainingMs: 5 * 60 * 60 * 1000,
      targetTime: end,
    });

    expect(getContestTimerState(start, end, null, t("2026-12-19T15:00:00Z"))).toBeNull();
  });

  it("handles contests without start_time or end_time", () => {
    const now = t("2026-12-19T12:00:00Z");

    expect(getContestTimerState(null, null, null, now)).toBeNull();
    expect(getContestTimerState("2026-12-19T10:00:00Z", null, null, now)).toBeNull();
    expect(getContestTimerState(null, "2026-12-19T13:00:00Z", null, now)).toEqual({
      kind: "running",
      remainingMs: 60 * 60 * 1000,
      targetTime: "2026-12-19T13:00:00Z",
    });
  });
});

describe("getContestPhaseColor", () => {
  it("maps contest phases to gray, yellow, green, and violet", () => {
    expect(getContestPhaseColor({kind: "upcoming", remainingMs: 30 * 60 * 1000, targetTime: ""})).toBe("gray");
    expect(getContestPhaseColor({kind: "upcoming", remainingMs: 10 * 60 * 1000, targetTime: ""})).toBe("yellow");
    expect(getContestPhaseColor({kind: "running", remainingMs: 30 * 60 * 1000, targetTime: ""})).toBe("green");
    expect(getContestPhaseColor({kind: "running", remainingMs: 10 * 60 * 1000, targetTime: ""})).toBe("yellow");
    expect(getContestPhaseColor({kind: "virtual", remainingMs: 30 * 60 * 1000, targetTime: ""})).toBe("violet");
    expect(getContestPhaseColor({kind: "virtual", remainingMs: 10 * 60 * 1000, targetTime: ""})).toBe("yellow");
    expect(getContestPhaseColor(null, true)).toBe("gray");
    expect(getContestPhaseColor(null, false)).toBe("green");
  });
});

describe("formatRemaining", () => {
  it("formats hours, minutes, seconds, and multi-day durations", () => {
    expect(formatRemaining(0)).toBe("00:00:00");
    expect(formatRemaining(500)).toBe("00:00:01");
    expect(formatRemaining(60 * 1000)).toBe("00:01:00");
    expect(formatRemaining((2 * 3600 + 5 * 60 + 9) * 1000)).toBe("02:05:09");
    expect(formatRemaining((2 * 86400 + 3 * 3600 + 4 * 60 + 5) * 1000)).toBe("2д 03:04:05");
  });
});
