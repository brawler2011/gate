import {Container} from "@mantine/core";
import {useLoaderData, redirect} from "react-router-dom";

import {OrgTeamsTab} from "@/components/orgs/OrgTeamsTab";
import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {http, unwrapLoader} from "@/lib/api";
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
    throw redirect(`/${slug}/teams`);
  }

  const orgData = await unwrapLoader(
    http.GET("/organizations/{login}", {
      params: {path: {login: slug}},
    }),
  );
  const org = orgData.organization;

  const {data: teamsData, error: teamsErr, response: teamsResponse} = await http.GET("/teams", {
    params: {
      query: {
        page: currentPage,
        pageSize: 20,
        organization_id: org.id,
      },
    },
  });
  const teamsError = teamsErr ? {status: teamsResponse.status} : null;
  return {org, teamsError, teamsData};
}) satisfies LoaderFunction;

const OrgTeamsPage = (): ReactNode => {
  const data = useLoaderData<typeof loader>();
  const {org, teamsError, teamsData} = data;
  const teams = teamsData?.teams ?? [];
  return (
    <Container size="lg" pb="lg">
      <title>Команды</title>
      {teamsError ? (
        <ErrorDisplay error={teamsError} />
      ) : (
        <OrgTeamsTab teams={teams} orgLogin={org.login} orgId={org.id} canCreate={org.permissions.create} />
      )}
    </Container>
  );
};

export default OrgTeamsPage;
