type SlugEntity = string | {id: string; login?: string};

const entitySlug = (entity: SlugEntity): string =>
  typeof entity === "string" ? entity : (entity.login || entity.id);

const authReturnQuery = (pathname?: string | null): string => {
  if (!pathname || pathname === "/" || pathname.startsWith("/auth")) {
    return "";
  }
  return `?return_to=${encodeURIComponent(pathname)}`;
};

export const loginPath = (returnTo?: string | null): string =>
  `/auth/login${authReturnQuery(returnTo)}`;

export const registrationPath = (returnTo?: string | null): string =>
  `/auth/registration${authReturnQuery(returnTo)}`;

export const userProfilePath = (username: string): string => `/@${username}`;

export const userAvatarUrl = (username: string, imgId?: string | null): string | undefined =>
  imgId ? `/api/users/${encodeURIComponent(username)}/avatar?v=${encodeURIComponent(imgId)}` : undefined;

export const orgPath = (org: SlugEntity): string => `/${entitySlug(org)}`;

export const contestPath = (org: SlugEntity, contest: SlugEntity): string =>
  `${orgPath(org)}/${entitySlug(contest)}`;

export const problemPath = (org: SlugEntity, problemId: string): string =>
  `${orgPath(org)}/problems/${problemId}`;
