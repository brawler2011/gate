import {Container} from "@mantine/core";
import {useLoaderData, redirect} from "react-router-dom";

import {OrgProblemsTab} from "@/components/orgs/OrgProblemsTab";
import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {api, unwrap} from "@/lib/api";
import {parsePage} from "@/lib/lib";
import {problemMessage} from "@/lib/problemText";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams, request}: LoaderFunctionArgs) => {
  const searchParams = Object.fromEntries(new URL(request.url).searchParams);
  const {slug} = routeParams as {slug: string};
  const decoded = slug;

  if (decoded.startsWith("@")) {
    throw new Response("Страница не найдена", {status: 404});
  }

  const {page} = searchParams;
  const currentPage = parsePage(page);
  if (!currentPage) {
    throw redirect(`/${decoded}/problems`);
  }

  const orgData = await unwrap(
    api.GET("/organizations/{login}", {
      params: {path: {login: decoded}},
    }),
  );

  const {data: problemsData, error: problemsErr, response: problemsResponse} = await api.GET("/problems", {
    params: {
      query: {
        page: currentPage,
        pageSize: 20,
        organization_id: orgData.organization.id,
        include_shared: true,
        search: searchParams.search,
        tags: searchParams.tags?.split(","),
        exclude_tags: searchParams.exclude_tags?.split(","),
        any_tag: searchParams.any_tag === "true",
        ready_only: searchParams.ready_only === "true",
        difficulty_min: Number(searchParams.difficulty_min) || undefined,
        difficulty_max: Number(searchParams.difficulty_max) || undefined,
      },
    },
  });
  const problemsError = problemsErr
    ? {
      status: problemsResponse.status,
      message: problemMessage(problemsErr),
    }
    : null;
  return {orgData, problemsError, problemsData, searchParamsForPage: searchParams};
}) satisfies LoaderFunction;

const OrgProblemsPage = (): ReactNode => {
  const data = useLoaderData<typeof loader>();
  const {orgData, problemsError, problemsData, searchParamsForPage} = data;
  const org = orgData.organization;
  const problems = problemsData?.problems ?? [];
  const problemsPagination = problemsData?.pagination ?? {page_size: 50, total_items: 0, page: 1, total_pages: 0};
  return (
    <Container size="lg" pb="lg">
      <title>Задачи</title>
      {problemsError ? (
        <ErrorDisplay error={problemsError} />
      ) : (
        <OrgProblemsTab
          key={JSON.stringify(searchParamsForPage)}
          problems={problems}
          pagination={problemsPagination}
          org={org}
        />
      )}
    </Container>
  );
};

export default OrgProblemsPage;
