import {useLoaderData} from "react-router-dom";

import {DefaultLayout} from "@/components/shared";
import {ProfileContainer, ProfileHeader} from "@/components/users";
import {api, unwrap} from "@/lib/api";

import type {ReactNode} from "react";
import type {LoaderFunction, LoaderFunctionArgs} from "react-router-dom";

export const loader = (async ({params: routeParams}: LoaderFunctionArgs) => {
  const {username} = routeParams as {username: string};

  if (!username) {
    throw new Response("Страница не найдена", {status: 404});
  }

  const [{data: me}, userData] = await Promise.all([
    api.GET("/users/me"),
    getUser(username),
  ]);
  return {me, userData};
}) satisfies LoaderFunction;

const getUser = (username: string) =>
  unwrap(api.GET("/users/{username}", {params: {path: {username}}}));

const Page = (): ReactNode => {
  const {me, userData} = useLoaderData<typeof loader>();
  const currentUser = me?.user ?? null;
  const user = userData.user;
  return (
    <DefaultLayout headerUser={currentUser}>
      <title>@{user.username}</title>
      <ProfileContainer>
        <ProfileHeader
          username={user.username}
          role={user.role}
          imgId={user.img_id}
          createdAt={user.created_at}
          expiresAt={user.expires_at}
          claimedAt={user.claimed_at}
          isOwnProfile={currentUser?.id === user.id}
        />
      </ProfileContainer>
    </DefaultLayout>
  );
};

export default Page;
