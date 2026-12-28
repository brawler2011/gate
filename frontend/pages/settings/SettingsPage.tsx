import {Navigate, useLoaderData} from "react-router-dom";

import {UserSettingsContent} from "@/components/settings";
import {DefaultLayout} from "@/components/shared";
import {http} from "@/lib/api";

import type {ReactNode} from "react";
import type {LoaderFunction} from "react-router-dom";

export const loader = (async () => {
  const {data, error} = await http.GET("/users/me");
  return {error, data};
}) satisfies LoaderFunction;

const SettingsPage = (): ReactNode => {
  const loaded = useLoaderData<typeof loader>();
  const {error, data} = loaded;
  if (error || !data?.user || data.user.role === "guest") {
    return <Navigate to="/auth/login?return_to=/settings" replace />;
  }
  return (
    <DefaultLayout headerUser={data.user}>
      <title>Настройки</title>
      <UserSettingsContent initialUser={data.user} />
    </DefaultLayout>
  );
};

export default SettingsPage;
