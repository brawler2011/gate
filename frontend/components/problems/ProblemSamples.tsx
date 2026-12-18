"use client";

import {ActionIcon, Stack, Title, Tooltip} from "@mantine/core";
import {useClipboard} from "@mantine/hooks";
import {IconCheck, IconCopy} from "@tabler/icons-react";
import React, {type ReactNode} from "react";

import classes from "./ProblemSamples.module.css";

interface ProblemSampleItem {
  input: string;
  output: string;
}

export interface ProblemSamplesProps {
  samples: ProblemSampleItem[];
  title?: string;
}

const SampleCell = ({value, ariaLabel}: {value: string; ariaLabel: string}): ReactNode => {
  const clipboard = useClipboard({timeout: 2000});

  return (
    <div className={classes.sampleCell}>
      <pre className={classes.code}>{value}</pre>
      <Tooltip label={clipboard.copied ? "Скопировано!" : "Скопировать"} position="top" withArrow>
        <ActionIcon
          variant="subtle"
          color={clipboard.copied ? "green" : "gray"}
          onClick={() => clipboard.copy(value)}
          size="sm"
          className={classes.copyButton}
          aria-label={ariaLabel}
        >
          {clipboard.copied ? <IconCheck size={15} /> : <IconCopy size={15} />}
        </ActionIcon>
      </Tooltip>
    </div>
  );
};

export const ProblemSamples = ({
  samples,
  title = "Примеры",
}: ProblemSamplesProps): ReactNode => {
  if (!samples || samples.length === 0) {
    return null;
  }

  return (
    <Stack gap="sm">
      <Title order={3}>{title}</Title>
      <div className={classes.table}>
        <div className={classes.headerRow}>
          <div className={classes.headerCell}>Входные данные</div>
          <div className={classes.headerCell}>Выходные данные</div>
        </div>
        {samples.map((sample, index) => (
          <div key={index} className={classes.sampleRow}>
            <SampleCell
              value={sample.input}
              ariaLabel={`Скопировать входные данные примера ${index + 1}`}
            />
            <SampleCell
              value={sample.output}
              ariaLabel={`Скопировать выходные данные примера ${index + 1}`}
            />
          </div>
        ))}
      </div>
    </Stack>
  );
};
