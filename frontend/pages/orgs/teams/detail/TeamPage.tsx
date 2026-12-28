import {Avatar, Container, Group, Stack, Tabs, Text, Title} from "@mantine/core";
import {IconListDetails, IconTrophy, IconUsers} from "@tabler/icons-react";
import {useLoaderData, useLocation, useNavigate} from "react-router-dom";

import {AccessList} from "@/components/orgs/DirectAccessButton";
import {TeamContestsTab} from "@/components/orgs/TeamContestsTab";
import {TeamMembersManagement} from "@/components/orgs/TeamMembersManagement";
import {ErrorDisplay} from "@/components/shared/ErrorDisplay";
import {JoinLinkCard} from "@/components/shared/JoinLinkCard";
import {http, unwrapLoader} from "@/lib/api";
import {getOrgPermissions} from "@/lib/permissions";
import {problemMessage} from "@/lib/problemText";
import NotFound from "@/pages/NotFoundPage";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams}: LoaderFunctionArgs) => {
  const {slug, team_id} = routeParams as {slug: string; team_id: string};

  if (slug.startsWith("@")) {
    throw new Response("Страница не найдена", {status: 404});
  }

  const {data, error, response} = await http.GET("/teams/{id}", {
    params: {path: {id: team_id}},
  });
  const err = error ? {status: response.status} : null;
  const permissions = data?.team.permissions.manage ? await getOrgPermissions(slug) : null;
  return {team_id, slug, error: err, data, permissions};
}) satisfies LoaderFunction;

const TeamPage = (): ReactNode => {
  const loaded = useLoaderData<typeof loader>();
  const {hash, search} = useLocation();
  const navigate = useNavigate();
  const tab = hash === "#contests" || (hash === "#problems" && loaded.permissions?.manage_members)
    ? hash.slice(1) : "members";
  const {team_id, slug, error, data} = loaded;
  if (error) {
    if (error.status === 404) {
      return <NotFound />;
    }
    return (
      <Container size="sm" pb="lg">
        <ErrorDisplay error={error} />
      </Container>
    );
  }
  const team = data!.team;
  return (
    <Container size="md" pb="lg">
      <title>{team.name}</title>
      <Stack gap="xl">
        <Group wrap="nowrap">
          <Avatar size="lg" radius="xl" color="blue" aria-label={`Значок команды ${team.name}`}>
            {team.name.trim().slice(0, 2).toUpperCase()}
          </Avatar>
          <Stack gap="xs">
            <Title order={2}>{team.name}</Title>
            {team.description && (
              <Text c="dimmed" size="sm">
                {team.description}
              </Text>
            )}
          </Stack>
        </Group>

        <Tabs value={tab} keepMounted={false}
          onChange={(value) => navigate({search, hash: value === "members" ? "" : `#${value}`})}>
          <Tabs.List mb="md">
            <Tabs.Tab value="members" leftSection={<IconUsers size={16} />}>
              Участники
            </Tabs.Tab>
            <Tabs.Tab value="contests" leftSection={<IconTrophy size={16} />}>
              Контесты
            </Tabs.Tab>
            {loaded.permissions?.manage_members && (
              <Tabs.Tab value="problems" leftSection={<IconListDetails size={16} />}>
                Задачи
              </Tabs.Tab>
            )}
          </Tabs.List>

          <Tabs.Panel value="members">
            <Stack gap="md">
              {team.permissions.manage && (
                <JoinLinkCard
                  queryKey={["team-join-link", team_id]}
                  load={() => unwrapLoader(http.GET("/teams/{id}/join-link", {params: {path: {id: team_id}}}))}
                  reset={() => unwrapLoader(http.PUT("/teams/{id}/join-link", {params: {path: {id: team_id}}}))}
                  disable={async () => {
                    const {error} = await http.DELETE("/teams/{id}/join-link", {params: {path: {id: team_id}}});
                    if (error) {
                      throw new Error(problemMessage(error, "Не удалось выключить ссылку"));
                    }
                  }}
                  description="По ссылке можно вступить в команду и организацию без приглашения."
                />
              )}
              <TeamMembersManagement orgLogin={slug} teamId={team_id} />
            </Stack>
          </Tabs.Panel>

          <Tabs.Panel value="contests">
            {loaded.permissions?.manage_members ? (
              <AccessList login={slug} target={team_id} team contest
                canRevokeModerator={loaded.permissions.delete} />
            ) : <TeamContestsTab teamId={team_id} />}
          </Tabs.Panel>

          {loaded.permissions?.manage_members && (
            <Tabs.Panel value="problems">
              <AccessList login={slug} target={team_id} team contest={false} />
            </Tabs.Panel>
          )}
        </Tabs>
      </Stack>
    </Container>
  );
};

export default TeamPage;
