import {ActionIcon, Group, Stack, Title, Tooltip} from "@mantine/core";
import {IconEdit, IconFileTypePdf, IconFileZip} from "@tabler/icons-react";
import React, {type ReactNode} from "react";

import {ProblemLimits} from "./ProblemLimits";

export interface ProblemHeaderProps {
  title: string;
  letter?: string;
  timeLimit: number;
  memoryLimit: number;
  inputFile?: string;
  outputFile?: string;
  isManager?: boolean;
  problemId?: string;
  orgLogin?: string;
  pdfUrl?: string;
  filesUrl?: string;
}

export const ProblemHeader = ({
  title,
  letter = "A",
  timeLimit,
  memoryLimit,
  inputFile,
  outputFile,
  isManager,
  problemId,
  orgLogin,
  pdfUrl,
  filesUrl,
}: ProblemHeaderProps): ReactNode => {
  return (
    <Stack align="center" gap={0} w="fit-content" mx="auto" mb="sm">
      <Group gap="xs" align="center" justify="center">
        <Title order={2}>
          {letter && `${letter}. `}{title}
        </Title>
        {pdfUrl && (
          <Tooltip label="Условие в PDF" withArrow>
            <ActionIcon component="a" href={pdfUrl} target="_blank" rel="noreferrer" variant="subtle" color="gray" size="md" aria-label="Условие в PDF">
              <IconFileTypePdf size={18} />
            </ActionIcon>
          </Tooltip>
        )}
        {filesUrl && (
          <Tooltip label="Файлы задачи" withArrow>
            <ActionIcon component="a" href={filesUrl} download variant="subtle" color="gray" size="md" aria-label="Файлы задачи">
              <IconFileZip size={18} />
            </ActionIcon>
          </Tooltip>
        )}
        {isManager && problemId && (
          <Tooltip label="Редактировать задачу" withArrow>
            <ActionIcon
              component="a"
              href={orgLogin ? `/${orgLogin}/problems/${problemId}` : `/problems/${problemId}`}
              target="_blank"
              rel="noopener noreferrer"
              variant="subtle"
              color="gray"
              size="md"
            >
              <IconEdit size={18} />
            </ActionIcon>
          </Tooltip>
        )}
      </Group>
      <ProblemLimits timeLimit={timeLimit} memoryLimit={memoryLimit} inputFile={inputFile} outputFile={outputFile} />
    </Stack>
  );
};
