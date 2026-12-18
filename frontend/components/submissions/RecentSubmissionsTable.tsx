"use client";

import {Loader, Table, Text, Tooltip} from "@mantine/core";
import {useContext, useState} from "react";

import tableClasses from "@/components/shared/DataTable.module.css";
import {SubmissionsHighlights} from "@/contexts/SubmissionsProvider";
import {ShortVerdictString, StateColor, StateString, TimeBeautify} from "@/lib/lib";

import styles from "./RecentSubmissionsTable.module.css";
import {SubmissionDetailsModal} from "./SubmissionDetailsModal";
import {SubmissionKindBadge} from "./SubmissionKindBadge";

import type {SubmissionsListItemModel} from "@/contracts/core/v1/schema";
import type {SubmissionWithProgress} from "@/lib/submissions";
import type {ReactNode} from "react";

type RecentSubmissionsTableProps = {
  submissions: SubmissionsListItemModel[];
  showScore: boolean;
};

const StatusCell = ({submission}: {submission: SubmissionWithProgress}) => {
  const {state, progress, failed_test, pretests} = submission;

  if (state === 1 && !progress) {
    return (
      <div className={styles.queueStatus}>
        <Loader size="xs" />
        <span>В очереди</span>
      </div>
    );
  }

  if (progress) {
    const phaseLabels = {
      queued: "В очереди",
      compiling: "Компиляция",
      testing: `Тест ${progress.testNumber}`,
    };

    return (
      <div className={styles.statusCell}>
        <Loader size="xs" />
        <span>{phaseLabels[progress.phase]}</span>
      </div>
    );
  }

  const shortVerdict = ShortVerdictString(state, failed_test, pretests);
  const fullVerdict = StateString(state, failed_test, pretests);

  return (
    <Tooltip label={fullVerdict} withArrow>
      <Text fz="sm" c={StateColor(state)} fw={600}>
        {shortVerdict}
      </Text>
    </Tooltip>
  );
};

export const RecentSubmissionsTable = ({
  submissions,
  showScore,
}: RecentSubmissionsTableProps): ReactNode => {
  const [selectedSubmissionId, setSelectedSubmissionId] = useState<string | null>(null);
  const highlights = useContext(SubmissionsHighlights);

  if (submissions.length === 0) {
    return null;
  }

  return (
    <>
      <div className={tableClasses.tableContainer} style={{width: "100%"}}>
        <Table className={tableClasses.table}>
          <Table.Thead className={tableClasses.thead}>
            <Table.Tr>
              <Table.Th ta="center">Дата отправки</Table.Th>
              <Table.Th ta="center">Статус</Table.Th>
              {showScore && <Table.Th ta="center">Баллы</Table.Th>}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody className={tableClasses.tbody}>
            {submissions.map((submission) => (
              <Table.Tr
                key={submission.id}
                className={[
                  highlights.has(submission.id) ? styles.rowHighlight : "",
                  submission.result_hidden ? "" : styles.clickable,
                ].join(" ")}
                onClick={submission.result_hidden ? undefined : () => setSelectedSubmissionId(submission.id)}
              >
                <Table.Td ta="center">
                  <Text fz="sm" fw={500} style={{whiteSpace: "nowrap"}}>{TimeBeautify(submission.created_at)}</Text>
                  <SubmissionKindBadge kind={submission.kind} />
                </Table.Td>
                <Table.Td ta="center">
                  <StatusCell submission={submission} />
                </Table.Td>
                {showScore && <Table.Td ta="center">{submission.score}</Table.Td>}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </div>

      <SubmissionDetailsModal
        submissionId={selectedSubmissionId}
        opened={Boolean(selectedSubmissionId)}
        onClose={() => setSelectedSubmissionId(null)}
      />
    </>
  );
};
