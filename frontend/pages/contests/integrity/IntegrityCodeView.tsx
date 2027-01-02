import {Box, Text} from "@mantine/core";
import {useEffect, useRef, type ReactNode} from "react";

import type {IntegrityLineRange} from "@/contracts/core/v1/schema";

type IntegrityCodeViewProps = {
  code: string;
  evidenceLines?: number[];
  matchedRanges?: IntegrityLineRange[];
  maxHeight?: number | string;
};

const buildRangeSet = (ranges?: IntegrityLineRange[]): Set<number> => {
  const out = new Set<number>();
  if (!ranges) {
    return out;
  }
  for (const r of ranges) {
    for (let ln = r.start; ln <= r.end; ln += 1) {
      out.add(ln);
    }
  }
  return out;
};

export const IntegrityCodeView = ({
  code,
  evidenceLines,
  matchedRanges,
  maxHeight = 420,
}: IntegrityCodeViewProps): ReactNode => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const evSet = new Set(evidenceLines ?? []);
  const matchSet = buildRangeSet(matchedRanges);
  const lines = code.split(/\r?\n/);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) {
      return;
    }
    const first = el.querySelector<HTMLElement>("[data-hl='1']");
    if (first) {
      el.scrollTop = Math.max(0, first.offsetTop - Math.floor(el.clientHeight / 3));
    } else {
      el.scrollTop = 0;
    }
  }, [code, evidenceLines, matchedRanges]);

  if (!code) {
    return (
      <Box p="md">
        <Text size="sm" c="dimmed">Исходный код недоступен</Text>
      </Box>
    );
  }

  return (
    <Box
      ref={containerRef}
      style={{
        maxHeight,
        overflow: "auto",
        fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
        fontSize: 12.5,
        lineHeight: 1.48,
        padding: "8px 0",
        background: "var(--mantine-color-body)",
      }}
    >
      {lines.map((line, idx) => {
        const lineNo = idx + 1;
        const isEv = evSet.has(lineNo);
        const isMatch = matchSet.has(lineNo);
        let bg: string | undefined;
        if (isEv) {
          bg = "rgba(250, 176, 5, 0.25)";
        } else if (isMatch) {
          bg = "rgba(64, 192, 87, 0.2)";
        }
        return (
          <div
            key={lineNo}
            data-hl={isEv || isMatch ? "1" : undefined}
            style={{
              display: "flex",
              padding: "0 10px",
              whiteSpace: "pre",
              background: bg,
              fontWeight: isEv ? 600 : 400,
            }}
          >
            <span
              style={{
                width: 38,
                paddingRight: 10,
                textAlign: "right",
                color: "var(--mantine-color-dimmed)",
                userSelect: "none",
                flexShrink: 0,
              }}
            >
              {lineNo}
            </span>
            <span>{line}</span>
          </div>
        );
      })}
    </Box>
  );
};
