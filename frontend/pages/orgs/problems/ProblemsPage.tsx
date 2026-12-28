import {Container} from "@mantine/core";
import {useLoaderData, redirect} from "react-router-dom";

import {OrgProblemsTab} from "@/components/orgs/OrgProblemsTab";
import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {http, unwrapLoader} from "@/lib/api";
import {bankParams} from "@/lib/bankSearch";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams, request}: LoaderFunctionArgs) => {
  const searchParams = Object.fromEntries(new URL(request.url).searchParams);
  const {slug} = routeParams as {slug: string};

  if (slug.startsWith("@")) {
    throw new Response("Страница не найдена", {status: 404});
  }

  const {page} = searchParams;
  const currentPage = parsePage(page);
  if (!currentPage) {
    throw redirect(`/${slug}/problems`);
  }

  const orgData = await unwrapLoader(
    http.GET("/organizations/{login}", {
      params: {path: {login: slug}},
    }),
  );

  const applied = bankParams(searchParams);
  const {data: problemsData, error: problemsErr, response: problemsResponse} = await http.GET("/problems", {
    params: {
      query: {
        page: currentPage,
        pageSize: 20,
        organization_id: orgData.organization.id,
        include_shared: true,
        ...applied,
      },
    },
  });
  const problemsError = problemsErr ? {status: problemsResponse.status} : null;
  return {orgData, problemsError, problemsData, applied};
}) satisfies LoaderFunction;

const OrgProblemsPage = (): ReactNode => {
  const data = useLoaderData<typeof loader>();
  const {orgData, problemsError, problemsData, applied} = data;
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
          key={org.id}
          applied={applied}
          semantic={Boolean(problemsData?.semantic)}
          problems={problems}
          pagination={problemsPagination}
          org={org}
        />
      )}
    </Container>
  );
};

export default OrgProblemsPage;
