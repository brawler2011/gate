import {Stack, Text} from "@mantine/core";
import React, {type ReactNode} from "react";

const prettifyTimeLimit = (timeLimit: number): string => {
  if (timeLimit % 1000 === 0) {
    return `${timeLimit / 1000} сек`;
  }
  return `${timeLimit} мс`;
};

const prettifyMemoryLimit = (memoryLimit: number): string => {
  if (memoryLimit % 1000 === 0) {
    return `${memoryLimit / 1000} ГБ`;
  }
  return `${memoryLimit} МБ`;
};

export interface ProblemLimitsProps {
  timeLimit: number;
  memoryLimit: number;
  inputFile?: string;
  outputFile?: string;
}

export const ProblemLimits = ({timeLimit, memoryLimit, inputFile, outputFile}: ProblemLimitsProps): ReactNode => {
  return (
    <Stack align="center" gap={0} mt={4}>
      {(inputFile || outputFile) && (
        <>
          <Text size="sm" lh={1.3}>ввод: {inputFile || "стандартный ввод"}</Text>
          <Text size="sm" lh={1.3}>вывод: {outputFile || "стандартный вывод"}</Text>
        </>
      )}
      <Text size="sm" lh={1.3}>
        ограничение по времени: {prettifyTimeLimit(timeLimit)}
      </Text>
      <Text size="sm" lh={1.3}>
        ограничение по памяти: {prettifyMemoryLimit(memoryLimit)}
      </Text>
    </Stack>
  );
};
