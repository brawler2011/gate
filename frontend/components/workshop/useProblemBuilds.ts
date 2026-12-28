import {skipToken, useQuery, type UseQueryResult} from "@tanstack/react-query";

import {http, unwrap} from "@/lib/api";

import type {ProblemBuild, ProblemBuildMetadata, ProblemBuildSummary} from "@/contracts/core/v1/schema";

export const isBuildActive = (build: ProblemBuildMetadata): boolean =>
  build.state === "queued" || build.state === "running";

export const useProblemBuilds = (problemId: string, enabled = true): UseQueryResult<ProblemBuildSummary[]> =>
  useQuery({
    queryKey: ["problem-builds", problemId],
    queryFn: () => unwrap(http.GET("/problems/{id}/builds", {params: {path: {id: problemId}}})),
    refetchInterval: (query) => query.state.data?.some(isBuildActive) ? 2000 : false,
    enabled,
  });

export const useBuildReport = (problemId: string, buildId: string | undefined): UseQueryResult<ProblemBuild> =>
  useQuery({
    queryKey: ["problem-build", problemId, buildId],
    queryFn: buildId
      ? ({signal}) => unwrap(http.GET("/problems/{id}/builds/{buildId}", {params: {path: {id: problemId, buildId}}, signal}))
      : skipToken,
    refetchInterval: (query) => query.state.data && isBuildActive(query.state.data) ? 2000 : false,
  });
