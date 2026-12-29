import type {SubmissionsSelection} from "@/lib/submissions";

type SubmissionParams = Omit<SubmissionsSelection, "orgLogin" | "contestLogin" | "contestId">;

export const parseSubmissionParams = (request: Request, pageSize: number, _redirectTo: string): SubmissionParams => {
  const params = Object.fromEntries(new URL(request.url).searchParams);

  return {
    cursor: params.cursor || undefined,
    pageSize,
    userId: params.userId || undefined,
    problemId: params.problemId || undefined,
    state: params.state ? Number(params.state) : undefined,
    sortOrder: params.order === "asc" ? "asc" : "desc",
    language: params.language || undefined,
  };
};
