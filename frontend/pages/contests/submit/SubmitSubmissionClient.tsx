import {Box, Select, Stack} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useState} from "react";
import {useNavigate} from "react-router-dom";

import {CreateSubmissionForm} from "@/components/submissions/CreateSubmissionForm";
import {OutputsSubmissionForm} from "@/components/submissions/OutputsSubmissionForm";
import {api} from "@/lib/api";
import {useContestLanguages} from "@/lib/languages";
import {numberToLetters} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import classes from "./SubmitSubmissionClient.module.css";

import type {ContestModel, ContestProblemListItemModel, UserModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  contest: ContestModel;
  problems: ContestProblemListItemModel[];
  user: UserModel | null;
};

export const SubmitSubmissionClient = ({contest, problems, user}: Props): ReactNode => {
  const navigate = useNavigate();
  const [selectedProblemId, setSelectedProblemId] = useState<string | null>(
    problems.find((problem) => problem.permissions.submit)?.problem_id ?? null,
  );
  const selectedProblem = problems.find((problem) => problem.problem_id === selectedProblemId);
  const languages = useContestLanguages(contest.languages, selectedProblem?.languages);
  const [isSubmitted, setIsSubmitted] = useState(false);
  const mySubmissions = `/${contest.organization_login}/${contest.login}/mysubmissions?order=desc&userId=${user?.id}`;

  const statusSuffix = (status: ContestProblemListItemModel["status"]) => {
    if (status === "closed") {
      return " (приём закрыт)";
    }
    if (status === "hidden") {
      return " (скрыта)";
    }
    return "";
  };

  const problemOptions = problems.map((problem) => ({
    value: problem.problem_id,
    label: `${numberToLetters(problem.position)}. ${problem.title}${statusSuffix(problem.status)}`,
    disabled: !problem.permissions.submit,
  }));

  const handleSubmit = async (submission: FormData, language: string) => {
    if (!selectedProblemId) {
      console.error("No problem selected");
      return null;
    }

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
          problem_id: selectedProblemId,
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

    const result = response?.id ? 1 : null;

    if (result) {
      setIsSubmitted(true);
      navigate(mySubmissions);
    }

    return result;
  };

  const disabled = isSubmitted || !contest.permissions.submit || !selectedProblem?.permissions.submit;
  const selectedProblemLabel =
    problemOptions.find((o) => o.value === selectedProblemId)?.label ?? "Выберите задачу";
  const problemSelect = (
    <div className={classes.autoSizeSelect}>
      <span className={classes.autoSizeMirror} aria-hidden="true">
        {selectedProblemLabel}
      </span>
      <Select
        placeholder="Выберите задачу"
        variant="default"
        data={problemOptions}
        value={selectedProblemId}
        onChange={setSelectedProblemId}
        allowDeselect={false}
        disabled={isSubmitted}
        classNames={{input: classes.problemSelectInput}}
        style={{gridArea: "1 / 1", width: 0, minWidth: "100%"}}
        comboboxProps={{position: "bottom-start"}}
        styles={{dropdown: {minWidth: "max-content"}}}
      />
    </div>
  );

  if (problems.length === 0) {
    return (
      <Box style={{maxWidth: 740, margin: "0 auto"}}>
        <Stack gap="lg">
          <p>В этом контесте пока нет задач</p>
        </Stack>
      </Box>
    );
  }

  return (
    <Box style={{maxWidth: "100%", margin: "0 auto"}}>
      {selectedProblem?.type === "output-only" ? (
        <Stack gap="sm">
          {problemSelect}
          <OutputsSubmissionForm
            contestId={contest.id}
            problemId={selectedProblem.problem_id}
            disabled={disabled}
            onSubmitted={() => {
              setIsSubmitted(true);
              navigate(mySubmissions);
            }}
          />
        </Stack>
      ) : (
        <CreateSubmissionForm
          languages={languages}
          onSubmit={handleSubmit}
          large
          disabled={disabled}
          problemSelect={problemSelect}
        />
      )}
    </Box>
  );
};
