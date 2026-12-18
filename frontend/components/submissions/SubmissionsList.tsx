import {ActionIcon, Anchor, Group, Loader, Menu, MenuDropdown, MenuItem, MenuTarget, Table, TableScrollContainer, TableTbody, TableTd, TableTh, TableThead, TableTr, Text, Tooltip, Transition} from "@mantine/core";
import {IconBan, IconDots, IconEye, IconLockOpen, IconRefresh} from "@tabler/icons-react";
import React, {useEffect, useState, type ReactNode} from "react";
import {Link} from "react-router-dom";

import {languageName, useLanguages} from "@/lib/languages";
import {numberToLetters, ProblemTitle, ShortVerdictString, StateColor, StateString, SubmissionState, TimeBeautify} from "@/lib/lib";

import {SubmissionDetailsModal} from "./SubmissionDetailsModal";
import {SubmissionKindBadge} from "./SubmissionKindBadge";
import {SubmissionSanctionsModal, type SanctionActionType} from "./SubmissionSanctionsModal";
import styles from "./SubmissionsList.module.css";

import type {SubmissionWithProgress} from "@/lib/submissions";

const stop = (e: React.MouseEvent) => e.stopPropagation();

interface SubmissionsListProps {
  submissions: SubmissionWithProgress[];
  highlightedIds?: Set<string>;
  canRejudge?: boolean;
  onRejudgeSubmission?: (submissionId: string) => Promise<void>;
  rejudgingId?: string | null;
  showUser?: boolean;
}

const VerdictCell = ({submission}: {submission: SubmissionWithProgress}) => {
  const {state, progress, failed_test, pretests} = submission;

  if (submission.result_hidden) {
    return <Text span size="sm" c="dimmed">Скрыто</Text>;
  }

  if (state === 1 && !progress) {
    return (
      <div className={styles.queueText}>
        <Loader size="xs" />
        <span>В очереди...</span>
      </div>
    );
  }

  if (progress) {
    const phaseLabels = {
      queued: 'В очереди',
      compiling: 'Компиляция',
      testing: `Тест ${progress.testNumber}`
    };
    return (
      <div className={styles.progressText}>
        <Loader size="xs" />
        <span>{phaseLabels[progress.phase]}</span>
      </div>
    );
  }

  const shortVerdict = ShortVerdictString(state, failed_test, pretests);
  const fullVerdict = StateString(state, failed_test, pretests);

  return (
    <Tooltip label={fullVerdict} withArrow>
      <Text span size="sm" c={StateColor(state)} fw={600}>
        {shortVerdict}
      </Text>
    </Tooltip>
  );
};

interface SubmissionRowProps {
  submission: SubmissionWithProgress;
  isHighlighted: boolean;
  isNew: boolean;
  canRejudge?: boolean;
  onRejudgeSubmission?: (submissionId: string) => Promise<void>;
  rejudgingId?: string | null;
  showUser: boolean;
  onOpenDetails: (submissionId: string) => void;
  onOpenSanctionModal?: (action: SanctionActionType, sub: SubmissionWithProgress) => void;
}

const SubmissionRow = ({
  submission,
  isHighlighted,
  isNew,
  canRejudge,
  onRejudgeSubmission,
  rejudgingId,
  showUser,
  onOpenDetails,
  onOpenSanctionModal,
}: SubmissionRowProps) => {
  const languages = useLanguages();
  const [mounted, setMounted] = useState(!isNew);

  useEffect(() => {
    if (isNew) {
      const timer = setTimeout(() => setMounted(true), 10);
      return () => clearTimeout(timer);
    }
  }, [isNew]);

  const language = languageName(languages, submission.language);
  const problemTitle = ProblemTitle(submission.position, submission.problem_title);
  const rowClasses = [
    styles.row,
    isHighlighted ? styles.rowHighlight : '',
    isNew && mounted ? styles.rowNew : '',
  ].filter(Boolean).join(' ');

  return (
    <Transition
      mounted={mounted}
      transition="slide-down"
      duration={isNew ? 300 : 0}
      timingFunction="ease-out"
    >
      {(transitionStyles) => (
        <TableTr
          className={rowClasses}
          style={isNew ? transitionStyles : undefined}
          onClick={() => onOpenDetails(submission.id)}
        >
          <TableTd>
            <Group gap={6} wrap="nowrap">
              <Text size="sm" className={styles.numeric}>{TimeBeautify(submission.created_at)}</Text>
              <SubmissionKindBadge kind={submission.kind} />
            </Group>
          </TableTd>
          {showUser && (
            <TableTd className={styles.truncate}>
              {submission.username && (
                <Anchor component={Link} to={`/@${submission.username}`} c="inherit" size="sm" underline="hover" onClick={stop}>
                  {submission.username}
                </Anchor>
              )}
            </TableTd>
          )}
          <TableTd className={styles.truncate}>
            <Anchor
              component={Link}
              to={
                submission.organization_login && submission.contest_login
                  ? `/${submission.organization_login}/${submission.contest_login}/${numberToLetters(submission.position)}`
                  : `/${submission.contest_login}/${numberToLetters(submission.position)}`
              }
              c="inherit"
              size="sm"
              underline="hover"
              title={problemTitle}
              onClick={stop}
            >
              {problemTitle}
            </Anchor>
          </TableTd>
          <TableTd className={styles.truncate}>
            <Text size="sm" span title={language}>{language}</Text>
          </TableTd>
          <TableTd ta="center" className={styles.colVerdict}>
            <VerdictCell submission={submission} />
          </TableTd>
          <TableTd ta="right" className={styles.numeric}>
            <Text size="sm">{submission.time_stat === undefined ? "—" : `${submission.time_stat} ms`}</Text>
          </TableTd>
          <TableTd ta="right" className={styles.numeric}>
            <Text size="sm">{submission.memory_stat === undefined ? "—" : `${submission.memory_stat} КБ`}</Text>
          </TableTd>
          <TableTd className={styles.colActions} onClick={stop}>
            <Group gap={2} justify="flex-end" wrap="nowrap">
              <Tooltip label="Детали">
                <ActionIcon size="sm" variant="subtle" color="gray" aria-label="Детали" onClick={() => onOpenDetails(submission.id)}>
                  <IconEye size="1rem" />
                </ActionIcon>
              </Tooltip>
              {canRejudge && (
                <Tooltip label="Перетестировать посылку">
                  <ActionIcon
                    size="sm"
                    variant="subtle"
                    color="blue"
                    loading={rejudgingId === submission.id}
                    onClick={() => onRejudgeSubmission?.(submission.id)}
                  >
                    <IconRefresh size="1rem" />
                  </ActionIcon>
                </Tooltip>
              )}
              {canRejudge && submission.organization_login && submission.contest_login && (
                <Menu shadow="md" width={220} position="bottom-end">
                  <MenuTarget>
                    <Tooltip label="Модерация и санкции">
                      <ActionIcon size="sm" variant="subtle" color="gray">
                        <IconDots size="1rem" />
                      </ActionIcon>
                    </Tooltip>
                  </MenuTarget>
                  <MenuDropdown>
                    {submission.state === SubmissionState.DISQUALIFIED ? (
                      <MenuItem
                        color="blue"
                        leftSection={<IconLockOpen size={14} />}
                        onClick={() => onOpenSanctionModal?.("unblock_submission", submission)}
                      >
                        Разблокировать посылку
                      </MenuItem>
                    ) : (
                      <MenuItem
                        color="red"
                        leftSection={<IconBan size={14} />}
                        onClick={() => onOpenSanctionModal?.("block_submission", submission)}
                      >
                        Заблокировать посылку (DQ)
                      </MenuItem>
                    )}
                    <MenuItem
                      color="red"
                      leftSection={<IconBan size={14} />}
                      onClick={() => onOpenSanctionModal?.("block_problem", submission)}
                    >
                      Заблокировать задачу
                    </MenuItem>
                    <MenuItem
                      color="teal"
                      leftSection={<IconLockOpen size={14} />}
                      onClick={() => onOpenSanctionModal?.("unblock_problem", submission)}
                    >
                      Разблокировать задачу
                    </MenuItem>
                  </MenuDropdown>
                </Menu>
              )}
            </Group>
          </TableTd>
        </TableTr>
      )}
    </Transition>
  );
};

const SubmissionsList = ({
  submissions,
  highlightedIds = new Set(),
  canRejudge,
  onRejudgeSubmission,
  rejudgingId,
  showUser = true,
}: SubmissionsListProps): ReactNode => {
  const [selectedSubmissionId, setSelectedSubmissionId] = useState<string | null>(null);
  const [sanctionState, setSanctionState] = useState<{
    actionType: SanctionActionType;
    submission: SubmissionWithProgress;
  } | null>(null);

  return (
    <>
      <div className={styles.tableWrapper}>
        <TableScrollContainer minWidth={720} type="native">
          <Table className={styles.table} highlightOnHover>
            <TableThead>
              <TableTr>
                <TableTh>Когда</TableTh>
                {showUser && <TableTh>Кто</TableTh>}
                <TableTh>Задача</TableTh>
                <TableTh>Язык</TableTh>
                <TableTh ta="center" className={styles.colVerdict}>Вердикт</TableTh>
                <TableTh ta="right">Время</TableTh>
                <TableTh ta="right">Память</TableTh>
                <TableTh className={styles.colActions} />
              </TableTr>
            </TableThead>
            <TableTbody>
              {submissions.map((submission) => (
                <SubmissionRow
                  key={submission.id}
                  submission={submission}
                  isHighlighted={highlightedIds.has(submission.id)}
                  isNew={submission.isNew ?? false}
                  canRejudge={canRejudge}
                  onRejudgeSubmission={onRejudgeSubmission}
                  rejudgingId={rejudgingId}
                  showUser={showUser}
                  onOpenDetails={(id) => setSelectedSubmissionId(id)}
                  onOpenSanctionModal={(actionType, sub) =>
                    setSanctionState({actionType, submission: sub})
                  }
                />
              ))}
            </TableTbody>
          </Table>
        </TableScrollContainer>
      </div>
      {submissions.length === 0 && (
        <Text c="dimmed" ta="center" py="md">
          Посылок нет
        </Text>
      )}

      <SubmissionDetailsModal
        submissionId={selectedSubmissionId}
        opened={Boolean(selectedSubmissionId)}
        onClose={() => setSelectedSubmissionId(null)}
        canRejudge={canRejudge}
        onRejudge={onRejudgeSubmission}
        isRejudging={Boolean(rejudgingId && rejudgingId === selectedSubmissionId)}
      />

      <SubmissionSanctionsModal
        actionType={sanctionState?.actionType ?? null}
        onClose={() => setSanctionState(null)}
        contestId={sanctionState?.submission.contest_id}
        submissionId={sanctionState?.submission.id}
        userId={sanctionState?.submission.user_id}
        problemId={sanctionState?.submission.problem_id}
        username={sanctionState?.submission.username}
        problemTitle={sanctionState?.submission.problem_title}
      />
    </>
  );
};

export {SubmissionsList};
