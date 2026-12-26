import {Container} from "@mantine/core";
import {useLoaderData} from "react-router-dom";

import {OrgMembersManagement} from "@/components/orgs/OrgMembersManagement";
import {api} from "@/lib/api";
import {canOpenOrgMembers} from "@/lib/permissions";
import NotFound from "@/pages/NotFoundPage";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams}: LoaderFunctionArgs) => {
  const {slug} = routeParams as {slug: string};
  const decoded = slug;

  if (decoded.startsWith("@")) {
    throw new Response("Страница не найдена", {status: 404});
  }

  const {data} = await api.GET("/organizations/{login}", {params: {path: {login: decoded}}});
  return {decoded, permissions: data?.organization.permissions, orgId: data?.organization.id};
}) satisfies LoaderFunction;

const OrgMembersPage = (): ReactNode => {
  const data = useLoaderData<typeof loader>();
  const {decoded, permissions} = data;
  if (!permissions || !canOpenOrgMembers(permissions)) {
    return <NotFound />;
  }
  return (
    <Container size="lg" pb="lg">
      <title>Участники</title>
      <OrgMembersManagement orgLogin={decoded} batchOrgId={permissions.create ? data.orgId : undefined}
        canManageMembers={permissions.manage_members} owner={permissions.delete} />
    </Container>
  );
};

export default OrgMembersPage;
