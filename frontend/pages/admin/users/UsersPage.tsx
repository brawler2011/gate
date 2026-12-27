import {useSearchParams, Navigate} from "react-router-dom";

import {UsersContent} from "@/components/users";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";

const AdminUsersPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);
  const page = parsePage(searchParams.page);
  if (!page) {
    return <Navigate to="/admin/users" replace />;
  }
  const search = searchParams.search || undefined;
  const role = searchParams.role || undefined;

  return (
    <>
      <title>Пользователи</title>
      <UsersContent page={page} search={search} role={role} />
    </>
  );
};

export default AdminUsersPage;
