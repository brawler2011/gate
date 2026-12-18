import {ActionIcon, Alert, Badge, Box, Group, ScrollArea, Stack, Table, TableTbody, TableTd, TableTh, TableThead, TableTr, Text, Title, Tooltip} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconAlertTriangle, IconCheck, IconCopy, IconDownload, IconInfoCircle} from "@tabler/icons-react";

import tableClasses from "@/components/shared/DataTable.module.css";

import type {SubmissionTestDetailsModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

export const copyToClipboard = (text: string, label: string): void => {
  navigator.clipboard.writeText(text);
  notifications.show({
    title: "Скопировано",
    message: `${label} скопирован в буфер обмена`,
    color: "green",
    icon: <IconCheck size={16} />,
  });
};

const downloadTextFile = (content: string, filename: string) => {
  const blob = new Blob([content], {type: "text/plain;charset=utf-8"});
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
};

interface TestDataBlockProps {
  title: string;
  data?: string | null;
  filename?: string;
  badgeLabel?: string;
  badgeColor?: string;
}

const TestDataBlock = ({title, data, filename, badgeLabel, badgeColor}: TestDataBlockProps): ReactNode => {
  if (data === undefined || data === null) {
    return null;
  }

  const trimmed = data.trim();
  const displayData = trimmed.length === 0 ? "—" : data;

  return (
    <Stack gap={6}>
      <Group justify="space-between" wrap="nowrap">
        <Group gap="xs">
          <Text fw={600} size="sm">
            {title}
          </Text>
          {badgeLabel && (
            <Badge size="xs" color={badgeColor || "blue"} variant="light">
              {badgeLabel}
            </Badge>
          )}
        </Group>
        <Group gap={4}>
          <Tooltip label="Копировать в буфер">
            <ActionIcon
              size="sm"
              variant="subtle"
              color="gray"
              disabled={trimmed.length === 0}
              onClick={() => copyToClipboard(data, title)}
            >
              <IconCopy size={14} />
            </ActionIcon>
          </Tooltip>
          {filename && (
            <Tooltip label={`Скачать файл (${filename})`}>
              <ActionIcon
                size="sm"
                variant="subtle"
                color="blue"
                disabled={trimmed.length === 0}
                onClick={() => downloadTextFile(data, filename)}
              >
                <IconDownload size={14} />
              </ActionIcon>
            </Tooltip>
          )}
        </Group>
      </Group>
      <ScrollArea.Autosize mah={220} type="auto">
        <Box
          component="pre"
          m={0}
          p="xs"
          style={{
            fontFamily: "var(--mantine-font-family-monospace)",
            fontSize: "12px",
            whiteSpace: "pre-wrap",
            wordBreak: "break-all",
            backgroundColor: "var(--gate-bg-editor)",
            border: "1px solid var(--gate-border)",
            borderRadius: "var(--gate-radius-sm)",
          }}
        >
          {displayData}
        </Box>
      </ScrollArea.Autosize>
    </Stack>
  );
};

interface SubmissionTestResultsProps {
  testDetails?: SubmissionTestDetailsModel | null;
}

export const SubmissionTestResults = ({testDetails}: SubmissionTestResultsProps): ReactNode => {
  if (!testDetails) {
    return (
      <Alert
        icon={<IconInfoCircle size={16} />}
        title="Детали тестов скрыты"
        color="gray"
        variant="light"
      >
        Подробный протокол тестирования недоступен для этой посылки или ограничен настройками контеста.
      </Alert>
    );
  }

  const failedDetails = testDetails.failed_test_details;
  const tests = testDetails.tests;
  // The unnamed group is the testset, whose score is the submission's.
  const scoredGroups = (testDetails.groups ?? []).filter((g) => g.score !== undefined && g.name !== "");
  const scoredTests = Boolean(tests?.some((t) => t.points !== undefined));

  return (
    <>
      {failedDetails && (
        <Stack gap="sm">
          <Group justify="space-between">
            <Group gap="xs">
              <IconAlertTriangle size={20} color="var(--mantine-color-orange-6)" />
              <Title order={4}>
                Детали упавшего теста #{failedDetails.test_index}
              </Title>
            </Group>
          </Group>

          {failedDetails.is_truncated && (
            <Alert
              icon={<IconInfoCircle size={16} />}
              title="Данные теста обрезаны"
              color="orange"
              variant="light"
            >
              Входные/выходные данные превысили лимит 128 КБ и были частично обрезаны для оптимизации отображения.
            </Alert>
          )}

          <Stack gap="sm">
            <TestDataBlock
              title="Входные данные"
              data={failedDetails.input}
              filename={`test_${failedDetails.test_index}.in`}
            />

            <TestDataBlock
              title="Вывод программы участника"
              data={failedDetails.output}
              filename={`test_${failedDetails.test_index}.out`}
            />

            {failedDetails.answer && (
              <TestDataBlock
                title="Правильный ответ"
                data={failedDetails.answer}
                filename={`test_${failedDetails.test_index}.ans`}
              />
            )}

            {failedDetails.checker_output && (
              <TestDataBlock
                title="Лог чекера"
                data={failedDetails.checker_output}
                badgeLabel="Сообщение валидатора"
                badgeColor="indigo"
              />
            )}

            {failedDetails.error_message && !failedDetails.checker_output && (
              <TestDataBlock
                title="Сообщение об ошибке"
                data={failedDetails.error_message}
                badgeColor="red"
              />
            )}
          </Stack>
        </Stack>
      )}

      {scoredGroups.length > 0 && (
        <Stack gap="xs">
          <Title order={4}>
            Группы
          </Title>
          <div className={tableClasses.tableContainer}>
            <Table className={tableClasses.table}>
              <TableThead className={tableClasses.thead}>
                <TableTr>
                  <TableTh>Группа</TableTh>
                  <TableTh ta="center">Баллы</TableTh>
                </TableTr>
              </TableThead>
              <TableTbody className={tableClasses.tbody}>
                {scoredGroups.map((g) => (
                  <TableTr key={g.name}>
                    <TableTd>{g.name}</TableTd>
                    <TableTd ta="center">
                      {g.score} / {g.points}
                    </TableTd>
                  </TableTr>
                ))}
              </TableTbody>
            </Table>
          </div>
        </Stack>
      )}

      {tests && tests.length > 0 && (
        <Stack gap="xs">
          <Group justify="space-between">
            <Title order={4}>Протокол тестирования ({tests.length} тестов)</Title>
          </Group>
          <div className={tableClasses.tableContainer}>
            <ScrollArea.Autosize mah={300} type="auto">
              <Table className={tableClasses.table}>
                <TableThead className={tableClasses.thead}>
                  <TableTr>
                    <TableTh ta="center" style={{width: 60}}>#</TableTh>
                    <TableTh ta="center">Вердикт</TableTh>
                    {scoredTests && <TableTh ta="center">Баллы</TableTh>}
                    <TableTh ta="center">Время</TableTh>
                    <TableTh ta="center">Память</TableTh>
                  </TableTr>
                </TableThead>
                <TableTbody className={tableClasses.tbody}>
                  {tests.map((t) => {
                    const isOk = t.verdict === "OK" || t.verdict === "AC" || t.verdict === "Accepted";
                    const isFailed = failedDetails?.test_index === t.test_index;
                    return (
                      <TableTr
                        key={t.test_index}
                        style={isFailed ? {fontWeight: 600} : undefined}
                      >
                        <TableTd ta="center">{t.test_index}{t.sample ? " (пример)" : ""}</TableTd>
                        <TableTd ta="center">
                          <Badge
                            size="sm"
                            color={isOk ? "green" : "red"}
                            variant={isOk ? "light" : "filled"}
                          >
                            {t.verdict}
                          </Badge>
                        </TableTd>
                        {scoredTests && <TableTd ta="center">{t.points ?? "—"}</TableTd>}
                        <TableTd ta="center">{t.time_ms} ms</TableTd>
                        <TableTd ta="center">{t.memory_kb} КБ</TableTd>
                      </TableTr>
                    );
                  })}
                </TableTbody>
              </Table>
            </ScrollArea.Autosize>
          </div>
        </Stack>
      )}
    </>
  );
};
