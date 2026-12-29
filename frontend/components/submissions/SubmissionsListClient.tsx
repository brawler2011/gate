import {Button, Group, Modal, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconRefresh} from "@tabler/icons-react";
import React, {useState, type ReactNode} from "react";
import {Link, useLocation, useNavigate} from "react-router-dom";

import {QueryState} from "@/components/shared/QueryState";
import {useSubmissions} from "@/hooks/useSubmissions";
import {http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {SubmissionsList} from "./SubmissionsList";
import styles from "./SubmissionsList.module.css";

import type {SubmissionsSelection} from "@/lib/submissions";

interface SubmissionsListClientProps {
  selection: SubmissionsSelection;
  canRejudge?: boolean;
  showUser?: boolean;
}

type ModalState =
  | { type: "submission"; id: string }
  | { type: "problem"; problemId: string }
  | { type: "all" }
  | null;

export const SubmissionsListClient = ({
  selection,
  canRejudge = false,
  showUser,
}: SubmissionsListClientProps): ReactNode => {
  const {submissions, highlightedIds, data, error} = useSubmissions(selection);
  const filter = selection;
  const location = useLocation();
  const navigate = useNavigate();

  const [modalState, setModalState] = useState<ModalState>(null);
  const [loading, setLoading] = useState(false);
  const [rejudgingId, setRejudgingId] = useState<string | null>(null);

  if (!data) {
    return <QueryState error={error} />;
  }

  const handleRejudgeConfirm = async () => {
    if (!modalState) {
      return;
    }

    setLoading(true);
    let err: {detail?: string} | null | undefined = null;

    if (modalState.type === "submission") {
      setRejudgingId(modalState.id);
      const {error} = await http.POST("/contests/{contest_id}/rejudge", {
        params: {path: {contest_id: filter.contestId}},
        body: {submission_id: modalState.id},
      });
      err = error;
    } else if (modalState.type === "problem") {
      const {error} = await http.POST("/contests/{contest_id}/rejudge", {
        params: {path: {contest_id: filter.contestId}},
        body: {problem_id: modalState.problemId},
      });
      err = error;
    } else if (modalState.type === "all") {
      const {error} = await http.POST(
        "/contests/{contest_id}/rejudge",
        {
          params: {
            path: {
              contest_id: filter.contestId,
            },
          },
        },
      );
      err = error;
    }

    setLoading(false);
    setRejudgingId(null);
    setModalState(null);

    if (err) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(err, "Не удалось отправить решения на перетестирование"),
        color: "red",
      });
    } else {
      notifications.show({
        title: "Успешно",
        message: "Решения отправлены на повторную проверку",
        color: "green",
      });
    }
  };

  let modalTitle = "Перетестировать все решения контеста";
  if (modalState?.type === "submission") {
    modalTitle = "Перетестирование посылки";
  } else if (modalState?.type === "problem") {
    modalTitle = "Перетестировать все решения задачи";
  }

  let modalDescription = "Вы действительно хотите отправить ВСЕ решения контеста на повторную проверку?";
  if (modalState?.type === "submission") {
    modalDescription = "Вы действительно хотите отправить выбранное решение на повторную проверку?";
  } else if (modalState?.type === "problem") {
    modalDescription = "Вы действительно хотите отправить ВСЕ решения этой задачи в контесте на повторную проверку?";
  }

  const showRejudgeBar = Boolean(canRejudge && filter.orgLogin && filter.contestLogin);

  const buildUrl = (cursor?: string): string => {
    const params = new URLSearchParams();
    if (cursor) {
      params.set("cursor", cursor);
    }
    if (selection.userId) {
      params.set("userId", selection.userId);
    }
    if (selection.problemId) {
      params.set("problemId", selection.problemId);
    }
    if (selection.state !== undefined) {
      params.set("state", String(selection.state));
    }
    if (selection.language) {
      params.set("language", selection.language);
    }
    if (selection.sortOrder === "asc") {
      params.set("order", "asc");
    }
    const qs = params.toString();
    return qs ? `${location.pathname}?${qs}` : location.pathname;
  };

  return (
    <>
      <SubmissionsList
        submissions={submissions}
        highlightedIds={highlightedIds}
        canRejudge={canRejudge}
        onRejudgeSubmission={async (submissionId) => {
          setModalState({type: "submission", id: submissionId});
        }}
        rejudgingId={rejudgingId}
        showUser={showUser}
      />

      <div className={styles.footerBar}>
        <div className={styles.footerSpacer} />
        <div className={styles.footerCenter}>
          {(selection.cursor || data.next_cursor) && (
            <Group gap="xs">
              {selection.cursor && (
                <>
                  <Button size="sm" variant="default" component={Link} to={buildUrl()}>
                    В начало
                  </Button>
                  <Button size="sm" variant="default" onClick={() => navigate(-1)}>
                    Назад
                  </Button>
                </>
              )}
              {data.next_cursor && (
                <Button size="sm" variant="default" component={Link} to={buildUrl(data.next_cursor)}>
                  Далее
                </Button>
              )}
            </Group>
          )}
        </div>
        <div className={styles.footerRight}>
          {showRejudgeBar && (
            <Group justify="flex-end" gap="xs">
              {filter.problemId && (
                <Button
                  size="sm"
                  variant="default"
                  leftSection={<IconRefresh size={15} color="var(--mantine-color-orange-5)" />}
                  onClick={() =>
                    setModalState({type: "problem", problemId: filter.problemId!})
                  }
                >
                  Перетестировать задачу
                </Button>
              )}
              <Button
                size="sm"
                variant="default"
                leftSection={<IconRefresh size={15} color="var(--mantine-color-red-5)" />}
                onClick={() => setModalState({type: "all"})}
                styles={{
                  root: {
                    transition: "border-color 120ms ease, background-color 120ms ease",
                  },
                }}
              >
                Перетестировать все решения
              </Button>
            </Group>
          )}
        </div>
      </div>

      <Modal
        opened={modalState !== null}
        onClose={() => setModalState(null)}
        title={modalTitle}
        centered
      >
        <Text size="sm" mb="lg">
          {modalDescription}
        </Text>
        <Group justify="flex-end">
          <Button
            variant="default"
            onClick={() => setModalState(null)}
            disabled={loading}
          >
            Отмена
          </Button>
          <Button
            color="red"
            onClick={handleRejudgeConfirm}
            loading={loading}
          >
            Перетестировать
          </Button>
        </Group>
      </Modal>
    </>
  );
};
