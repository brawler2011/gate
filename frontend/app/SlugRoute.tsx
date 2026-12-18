import {lazy, type ReactNode} from "react";
import {Outlet, useParams, type LoaderFunctionArgs} from "react-router-dom";

const UserProfilePage = lazy(() => import("@/pages/users/UserPage"));

export const isUserProfileSlug = (slug?: string): boolean => Boolean(slug?.startsWith("@"));

export const OrganizationOrProfile = (): ReactNode => {
  const {slug = ""} = useParams();
  if (isUserProfileSlug(slug)) {
    return <UserProfilePage />;
  }
  return <Outlet />;
};

export const slugRouteLoader = async (args: LoaderFunctionArgs): Promise<unknown> => {
  if (!isUserProfileSlug(args.params.slug)) {
    return null;
  }
  const segments = new URL(args.request.url).pathname.split("/").filter(Boolean);
  if (segments.length !== 1) {
    throw new Response("Страница не найдена", {status: 404});
  }
  const {loader} = await import("@/pages/users/UserPage");
  return loader({...args, params: {username: args.params.slug!.slice(1)}});
};
