import {ActionIcon, Alert, Badge, Box, Button, Card, Divider, Group, ScrollArea, SimpleGrid, Stack, Table, TableTbody, TableTd, TableTh, TableThead, TableTr, Text, Title, Tooltip} from "@mantine/core";
import {useClipboard} from "@mantine/hooks";
import {notifications} from "@mantine/notifications";
import {IconAlertCircle, IconAlertTriangle, IconBan, IconCheck, IconCopy, IconDownload, IconFileCode, IconInfoCircle, IconLockOpen, IconRefresh} from "@tabler/icons-react";
import React, {useState, type ReactNode} from "react";
import {Link} from "react-router-dom";

import {CodeBlock} from "@/components/shared/CodeBlock";
import tableClasses from "@/components/shared/DataTable.module.css";
import {languageName, OUTPUTS_LANGUAGE, useLanguages} from "@/lib/languages";
import {numberToLetters, ProblemTitle, ShortVerdictString, StateColor, StateString, SubmissionState, TimeBeautify} from "@/lib/lib";

import {SubmissionKindBadge} from "./SubmissionKindBadge";
import {SubmissionSanctionsModal, type SanctionActionType} from "./SubmissionSanctionsModal";

import type {CompilationReason, SubmissionModel} from "@/contracts/core/v1/schema";

const compilationReasons: Record<CompilationReason, string> = {
  compile_error: "Ошибка компиляции или компоновки",
  time_limit: "Превышено время компиляции",
  memory_limit: "Превышен лимит памяти при компиляции",
  artifact_size_limit: "Превышен допустимый размер скомпилированного файла",
};

interface SubmissionDetailsContentProps {
  submission: SubmissionModel;
  canRejudge?: boolean;
  onRejudge?: (submissionId: string) => Promise<void>;
  isRejudging?: boolean;
}

const copyToClipboard = (text: string, label: string) => {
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

export const SubmissionDetailsContent = ({
  submission,
  canRejudge,
  onRejudge,
  isRejudging,
}: SubmissionDetailsContentProps): ReactNode => {
  const languages = useLanguages();
  const clipboard = useClipboard({timeout: 2000});
  const [sanctionAction, setSanctionAction] = useState<SanctionActionType | null>(null);

  const handleCopyCode = () => {
    clipboard.copy(submission.submission ?? "");
    notifications.show({
      title: "Успех",
      message: "Исходный код скопирован",
      color: "green",
      icon: <IconCheck size={16} />,
    });
  };

  const testDetails = submission.test_details;
  const failedDetails = testDetails?.failed_test_details;
  const compilerOutput = testDetails?.compiler_output;
  const compilationReason = testDetails?.compilation_reason;
  const verdict = submission.state === SubmissionState.COMPILATION_ERROR && compilationReason
    ? compilationReasons[compilationReason]
    : StateString(submission.state, submission.failed_test, submission.pretests);
  const tests = testDetails?.tests;
  const scoredTests = tests?.some((t) => t.points !== undefined) ?? false;
  // The unnamed group is the testset, whose score is the submission's.
  const scoredGroups = testDetails?.groups?.filter((g) => g.score !== undefined && g.name !== "") ?? [];

  const problemUrl =
    submission.organization_login && submission.contest_login
      ? `/${submission.organization_login}/${submission.contest_login}/${numberToLetters(submission.position)}`
      : `/problems/${submission.problem_id}`;

  return (
    <Stack gap="lg" w="100%">
      <Card withBorder radius="md" p="md" bg="var(--mantine-color-body)">
        <SimpleGrid cols={{base: 2, sm: 4}} spacing="md">
          <Box>
            <Text size="xs" c="dimmed">
              Отправитель
            </Text>
            <Link to={`/@${submission.username}`} style={{color: "inherit", textDecoration: "none"}}>
              <Text fw={600} c="blue" lineClamp={1}>
                {submission.username}
              </Text>
            </Link>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Задача
            </Text>
            <Link to={problemUrl} style={{color: "inherit", textDecoration: "none"}}>
              <Text fw={600} c="blue" lineClamp={1}>
                {ProblemTitle(submission.position, submission.problem_title)}
              </Text>
            </Link>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Язык
            </Text>
            <Badge variant="light" color="gray" tt="none">
              {languageName(languages, submission.language)}
            </Badge>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Время отправки
            </Text>
            <Group gap="xs" align="center">
              <Text size="sm" fw={500}>
                {TimeBeautify(submission.created_at)}
              </Text>
              <SubmissionKindBadge kind={submission.kind} />
            </Group>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Вердикт
            </Text>
            <Group gap="xs" align="center">
              <Badge color={StateColor(submission.state)} variant="filled" size="md">
                {submission.result_hidden ? "Скрыто" : ShortVerdictString(submission.state, submission.failed_test, submission.pretests)}
              </Badge>
              <Text size="xs" c={StateColor(submission.state)} fw={500}>
                {submission.result_hidden ? "Результат скрыт" : verdict}
              </Text>
            </Group>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Время выполнения
            </Text>
            <Text size="sm" fw={500}>
              {submission.time_stat === undefined ? "—" : `${submission.time_stat} ms`}
            </Text>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Использованная память
            </Text>
            <Text size="sm" fw={500}>
              {submission.memory_stat === undefined ? "—" : `${submission.memory_stat} КБ`}
            </Text>
          </Box>
          <Box>
            <Text size="xs" c="dimmed">
              Баллы
            </Text>
            <Text size="sm" fw={600}>
              {submission.score ?? "—"}
            </Text>
          </Box>
        </SimpleGrid>

        {canRejudge && (
          <>
            <Divider my="sm" />
            <Group justify="flex-end" gap="xs" wrap="wrap">
              {onRejudge && (
                <Button
                  variant="light"
                  color="orange"
                  size="xs"
                  leftSection={<IconRefresh size={14} />}
                  loading={isRejudging}
                  onClick={() => onRejudge(submission.id)}
                >
                  Перетестировать
                </Button>
              )}

              {submission.organization_login && submission.contest_login && (
                <>
                  {submission.state === SubmissionState.DISQUALIFIED ? (
                    <Button
                      variant="outline"
                      color="blue"
                      size="xs"
                      leftSection={<IconLockOpen size={14} />}
                      onClick={() => setSanctionAction("unblock_submission")}
                    >
                      Разблокировать посылку
                    </Button>
                  ) : (
                    <Button
                      variant="outline"
                      color="red"
                      size="xs"
                      leftSection={<IconBan size={14} />}
                      onClick={() => setSanctionAction("block_submission")}
                    >
                      Заблокировать посылку
                    </Button>
                  )}

                  <Button
                    variant="outline"
                    color="red"
                    size="xs"
                    leftSection={<IconBan size={14} />}
                    onClick={() => setSanctionAction("block_problem")}
                  >
                    Заблокировать задачу
                  </Button>

                  <Button
                    variant="outline"
                    color="teal"
                    size="xs"
                    leftSection={<IconLockOpen size={14} />}
                    onClick={() => setSanctionAction("unblock_problem")}
                  >
                    Разблокировать задачу
                  </Button>
                </>
              )}
            </Group>
          </>
        )}
      </Card>

      {submission.ban_reason && (
        <Alert
          icon={<IconAlertTriangle size={18} />}
          title="Причина дисквалификации (DQ)"
          color="red"
          variant="light"
          radius="md"
        >
          <Text size="sm">{submission.ban_reason}</Text>
        </Alert>
      )}

      {compilerOutput && (
        <Stack gap="xs">
          <Group justify="space-between">
            <Group gap="xs">
              <IconAlertCircle size={20} color="var(--mantine-color-red-6)" />
              <Title order={4} c="red.6">
                Вывод компилятора
              </Title>
            </Group>
            <Button
              size="xs"
              variant="subtle"
              color="gray"
              leftSection={<IconCopy size={14} />}
              onClick={() => copyToClipboard(compilerOutput, "Лог компилятора")}
            >
              Копировать лог
            </Button>
          </Group>
          <Box
            component="pre"
            m={0}
            p="sm"
            style={{
              fontFamily: "var(--mantine-font-family-monospace)",
              fontSize: "12px",
              whiteSpace: "pre-wrap",
              wordBreak: "break-all",
              backgroundColor: "var(--gate-bg-editor)",
              border: "1px solid var(--gate-border)",
              color: "var(--mantine-color-red-text)",
              borderRadius: "var(--gate-radius-sm)",
            }}
          >
            {compilerOutput}
          </Box>
          {testDetails?.compiler_output_truncated && (
            <Text size="xs" c="dimmed">Показано только начало вывода компилятора.</Text>
          )}
        </Stack>
      )}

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

      {!testDetails && (
        <Alert
          icon={<IconInfoCircle size={16} />}
          title="Детали тестов скрыты"
          color="gray"
          variant="light"
        >
          Подробный протокол тестирования недоступен для этой посылки или ограничен настройками контеста.
        </Alert>
      )}

      {submission.language === OUTPUTS_LANGUAGE ? (
        <Card withBorder radius="md" p="md" bg="var(--mantine-color-body)">
          <Group justify="space-between" align="center">
            <Group gap="xs">
              <IconFileCode size={20} />
              <Title order={4}>Отправленные ответы</Title>
            </Group>
            {submission.submission === undefined ? (
              <Text c="dimmed">Ответы скрыты</Text>
            ) : (
              <Button size="xs" variant="light" component="a" href={`/api/submissions/${submission.id}/outputs.zip`} download leftSection={<IconDownload size={14} />}>
                Скачать архив
              </Button>
            )}
          </Group>
        </Card>
      ) : (
        <Stack gap="xs">
          <Group justify="space-between" align="center">
            <Group gap="xs">
              <IconFileCode size={20} />
              <Title order={4}>Исходный код решения</Title>
            </Group>
            <Button
              size="xs"
              variant="light"
              color={clipboard.copied ? "green" : "blue"}
              leftSection={clipboard.copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
              onClick={handleCopyCode}
              disabled={submission.submission === undefined}
            >
              {clipboard.copied ? "Скопировано!" : "Копировать код"}
            </Button>
          </Group>

          {submission.submission === undefined ? (
            <Text c="dimmed">Исходный код скрыт</Text>
          ) : (
            <CodeBlock
              code={submission.submission}
              syntax={languages.find((language) => language.id === submission.language)?.syntax ?? ""}
            />
          )}
        </Stack>
      )}

      <SubmissionSanctionsModal
        actionType={sanctionAction}
        onClose={() => setSanctionAction(null)}
        contestId={submission.contest_id}
        submissionId={submission.id}
        userId={submission.user_id}
        problemId={submission.problem_id}
        username={submission.username}
        problemTitle={submission.problem_title}
      />
    </Stack>
  );
};
