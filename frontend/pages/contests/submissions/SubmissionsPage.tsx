import {Container, Stack} from "@mantine/core";
import {useLoaderData, redirect} from "react-router-dom";

import {SubmissionsListClient} from "@/components/submissions";
import {http, unwrapLoader} from "@/lib/api";

import {parseSubmissionParams} from "../submissionParams";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams, request}: LoaderFunctionArgs) => {
  const {slug, contestLogin} = routeParams as {slug: string; contestLogin: string};
  const parsedParams = parseSubmissionParams(request, PAGE_SIZE, `/${slug}/${contestLogin}/submissions`);

  const {contest} = await unwrapLoader(
    http.GET("/organizations/{org_login}/contests/{contest_login}", {
      params: {path: {org_login: slug, contest_login: contestLogin}},
    }),
  );

  if (!contest.permissions.list_submissions) {
    throw redirect(`/${slug}/${contestLogin}`);
  }

  const selection = {orgLogin: slug, contestLogin, contestId: contest.id, ...parsedParams};
  return {canRejudge: contest.permissions.manage, selection};
}) satisfies LoaderFunction;

const PAGE_SIZE = 15;

const Page = (): ReactNode => {
  const {canRejudge, selection} = useLoaderData<typeof loader>();
  return (
    <Container size="xl" pb="xl">
      <title>Посылки</title>
      <Stack gap="md">
        <SubmissionsListClient selection={selection} canRejudge={canRejudge} />
      </Stack>
    </Container>
  );
};

export default Page;
