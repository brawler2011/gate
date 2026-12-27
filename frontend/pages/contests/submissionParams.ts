import {redirect} from "react-router-dom";

import {parsePage} from "@/lib/lib";

import type {SubmissionsSelection} from "@/lib/submissions";

type SubmissionParams = Omit<SubmissionsSelection, "orgLogin" | "contestLogin" | "contestId">;

export const parseSubmissionParams = (request: Request, pageSize: number, redirectTo: string): SubmissionParams => {
  const params = Object.fromEntries(new URL(request.url).searchParams);
  const page = parsePage(params.page);
  if (!page) {
    throw redirect(redirectTo);
  }

  return {
    page,
    pageSize,
    userId: params.userId || undefined,
    problemId: params.problemId || undefined,
    state: params.state ? Number(params.state) : undefined,
    sortOrder: params.order === "asc" ? "asc" : "desc",
    language: params.language || undefined,
  };
};
