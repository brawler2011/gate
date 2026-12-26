import {Anchor} from "@mantine/core";
import {notifications} from "@mantine/notifications";

import {problemMessage} from "@/lib/problemText";

import type {Problem} from "@/contracts/core/v1/schema";

export const showSubmissionError = (error: Problem, kind: "program" | "outputs" = "program"): void => {
  const outputs = kind === "outputs";
  const id = error.code === "duplicate_submission" && error.params?.submission_id;
  notifications.show({
    title: outputs ? "Ответы не отправлены" : "Решение не отправлено",
    message: typeof id === "string" && id
      ? <>Дубликат посылки <Anchor href={`/submissions/${id}`}>#{id.slice(0, 8)}</Anchor></>
      : problemMessage(error, outputs ? "Не удалось отправить ответы" : "Не удалось отправить решение"),
    color: "red",
  });
};
