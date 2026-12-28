import {Container, Stack} from "@mantine/core";
import {useLoaderData, redirect, Navigate} from "react-router-dom";

import {SubmissionsListClient} from "@/components/submissions";
import {http, unwrapLoader} from "@/lib/api";

import {parseSubmissionParams} from "../submissionParams";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams, request}: LoaderFunctionArgs) => {
  const {slug, contestLogin} = routeParams as {slug: string; contestLogin: string};
  const parsedParams = parseSubmissionParams(request, PAGE_SIZE, `/${slug}/${contestLogin}/mysubmissions`);

  const [contestData, {data: me}] = await Promise.all([
    unwrapLoader(
      http.GET("/organizations/{org_login}/contests/{contest_login}", {
        params: {path: {org_login: slug, contest_login: contestLogin}},
      }),
    ),
    http.GET("/users/me"),
  ]);
  const user = me?.user ?? null;
  if (!user) {
    throw redirect('/auth/login');
  }
  const selection = {orgLogin: slug, contestLogin, contestId: contestData.contest.id, ...parsedParams, userId: user.id};
  return {selection, canList: contestData.contest.permissions.list_own_submissions};
}) satisfies LoaderFunction;

const PAGE_SIZE = 20;

const Page = (): ReactNode => {
  const {selection, canList} = useLoaderData<typeof loader>();
  if (!canList) {
    return <Navigate to={`/${selection.orgLogin}/${selection.contestLogin}`} replace />;
  }
  return (
    <Container size="xl" pb="xl">
      <title>Мои посылки</title>
      <Stack gap="md">
        <SubmissionsListClient selection={selection} showUser={false} />
      </Stack>
    </Container>
  );
};

export default Page;
