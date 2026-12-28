import {Container, Stack} from "@mantine/core";
import {useLoaderData} from "react-router-dom";

import {DefaultLayout} from "@/components/shared";
import {ProfileHeader} from "@/components/users";
import {http, unwrapLoader} from "@/lib/api";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams}: LoaderFunctionArgs) => {
  const {username} = routeParams as {username: string};

  if (!username) {
    throw new Response("Страница не найдена", {status: 404});
  }

  const [{data: me}, userData] = await Promise.all([
    http.GET("/users/me"),
    unwrapLoader(http.GET("/users/{username}", {params: {path: {username}}})),
  ]);
  return {me, userData};
}) satisfies LoaderFunction;

const Page = (): ReactNode => {
  const {me, userData} = useLoaderData<typeof loader>();
  const currentUser = me?.user ?? null;
  const user = userData.user;
  return (
    <DefaultLayout headerUser={currentUser}>
      <title>@{user.username}</title>
      <Container size="md" px={0}>
        <Stack gap="lg">
          <ProfileHeader
            username={user.username}
            role={user.role}
            imgId={user.img_id}
            createdAt={user.created_at}
            expiresAt={user.expires_at}
            claimedAt={user.claimed_at}
            isOwnProfile={currentUser?.id === user.id}
          />
        </Stack>
      </Container>
    </DefaultLayout>
  );
};

export default Page;
