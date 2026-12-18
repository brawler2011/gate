import {Box, Container, NavLink, Paper, Stack, Text, Title} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import React, {type ReactNode} from "react";
import {Link} from "react-router-dom";

import {Problem} from "@/components/problems/Problem";
import {CreateSubmissionForm} from "@/components/submissions/CreateSubmissionForm";
import {OutputsSubmissionForm} from "@/components/submissions/OutputsSubmissionForm";
import {RecentSubmissionsTable} from "@/components/submissions/RecentSubmissionsTable";
import {api} from "@/lib/api";
import {CONTEST_SIDEBAR_LEFT_WIDTH, CONTEST_SIDEBAR_RIGHT_WIDTH} from "@/lib/constants";
import {useContestLanguages} from "@/lib/languages";
import {numberToLetters} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import type {ContestModel, ContestProblemListItemModel, ContestProblemModel, SubmissionsListItemModel, UserModel} from "@/contracts/core/v1/schema";

type PageProps = {
  tasks: ContestProblemListItemModel[];
  contest: ContestModel;
  task: ContestProblemModel;
  submissions: SubmissionsListItemModel[];
  problemId: string;
  user: UserModel | null;
  isManager?: boolean;
};

const Task = ({
  tasks,
  contest,
  task,
  submissions,
  problemId,
  user,
  isManager,
}: PageProps): ReactNode => {
  const languages = useContestLanguages(contest.languages, task.languages);
  const ended = contest.end_time !== undefined && contest.end_time !== null && new Date(contest.end_time) <= new Date();
  const onSubmit = async (
    submission: FormData,
    language: string,
  ): Promise<number | null> => {
    const submissionData = submission.get("submission");
    let submissionContent = "";
    if (submissionData instanceof File) {
      submissionContent = await submissionData.text();
    } else if (typeof submissionData === "string") {
      submissionContent = submissionData;
    }

    const {data: response, error} = await api.POST("/submissions", {
      params: {
        query: {
          problem_id: problemId,
          contest_id: contest.id,
          language,
        },
      },
      body: {
        submission: submissionContent,
      },
    });

    if (error) {
      notifications.show({title: "Решение не отправлено", message: problemMessage(error, "Не удалось отправить решение"), color: "red"});
      return null;
    }

    return response?.id ? 1 : null;
  };

  return (
    <Box maw="1920px" mx="auto" w="100%">
      <Box
        style={{
          display: "flex",
          gap: "16px",
          alignItems: "flex-start",
        }}
      >
        <Box style={{width: CONTEST_SIDEBAR_LEFT_WIDTH}} visibleFrom="sm">
          <Paper
            shadow="sm"
            radius="md"
            p="md"
            withBorder
            bg="var(--mantine-color-gray-light)"
            style={{
              maxHeight: "calc(100vh - 32px)",
              overflowY: "auto",
              position: "sticky",
              top: "16px",
            }}
          >
            <Stack gap="sm">
              <Title order={5} c="dimmed">
                Задачи
              </Title>
              <Stack gap="xs">
                {tasks.map((t, index) => {
                  const letter = numberToLetters(t.position);
                  const isCurrent = t.problem_id === problemId;
                  const isActive = isCurrent;

                  return (
                    <NavLink
                      key={t.problem_id || index}
                      component={Link}
                      to={`/${contest.organization_login}/${contest.login}/${letter}`}
                      label={`${letter}. ${t.title}`}
                      active={isActive}
                      styles={{
                        root: {
                          borderRadius: "var(--mantine-radius-sm)",
                          fontWeight: isActive ? 600 : 400,
                          backgroundColor: isActive
                            ? "light-dark(var(--mantine-color-gray-2), var(--mantine-color-dark-5))"
                            : "transparent",
                          color: isActive
                            ? "light-dark(var(--mantine-color-dark-9), var(--mantine-color-gray-0))"
                            : "light-dark(var(--mantine-color-dark-6), var(--mantine-color-gray-3))",
                          "&:hover": {
                            backgroundColor: isActive
                              ? "light-dark(var(--mantine-color-gray-3), var(--mantine-color-dark-4))"
                              : "light-dark(var(--mantine-color-gray-2), var(--mantine-color-dark-5))",
                          },
                        },
                      }}
                    />
                  );
                })}
              </Stack>
            </Stack>
          </Paper>
        </Box>

        <Box style={{flex: 1}}>
          <Container size="lg" px={0} mx={0} style={{maxWidth: "100%"}}>
            <Box>
              <Problem
                problem={task}
                letter={numberToLetters(task.position)}
                problemId={task.problem_id}
                isManager={isManager}
                orgLogin={contest.organization_login}
                hideStatements={contest.hide_statements}
                assetUrl={(path) => {
                  const hash = task.assets[path];
                  return hash && `/api/contests/${contest.id}/problems/${task.problem_id}/assets/${hash}`;
                }}
                pdfUrl={contest.permissions.download_pdfs ? `/api/contests/${contest.id}/problems/${task.problem_id}/statement.pdf` : undefined}
                filesUrl={task.files ? `/api/contests/${contest.id}/problems/${task.problem_id}/files.zip` : undefined}
              />
            </Box>
          </Container>
        </Box>

        {user && (
          <Box
            visibleFrom="sm"
            style={{width: CONTEST_SIDEBAR_RIGHT_WIDTH}}
          >
            <Stack gap="md">
              <Paper
                shadow="sm"
                radius="md"
                p="md"
                withBorder
                bg="var(--mantine-color-gray-light)"
                style={{width: "100%"}}
              >
                {task.type === "output-only" ? (
                  <OutputsSubmissionForm
                    contestId={contest.id}
                    problemId={task.problem_id}
                    disabled={!task.permissions.submit}
                  />
                ) : (
                  <CreateSubmissionForm languages={languages} onSubmit={onSubmit} disabled={!task.permissions.submit} />
                )}
                {task.disabled && <Text size="sm" c="dimmed">Приём посылок по этой задаче временно отключён</Text>}
                {!task.disabled && !task.permissions.submit && !contest.enable_upsolving && ended && (
                  <Text size="sm" c="dimmed" mt="xs">Контест завершён, дорешивание отключено</Text>
                )}
              </Paper>

              <RecentSubmissionsTable
                submissions={submissions}
                showScore={contest.ranking === "points"}
              />
            </Stack>
          </Box>
        )}
      </Box>
    </Box>
  );
};

export {Task};
