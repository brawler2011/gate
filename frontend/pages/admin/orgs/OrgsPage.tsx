import {useSearchParams, Navigate} from "react-router-dom";

import {AdminOrgsContent} from "@/components/admin";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";

const AdminOrgsPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);
  const page = parsePage(searchParams.page);
  if (!page) {
    return <Navigate to="/admin/orgs" replace />;
  }
  const search = searchParams.search || undefined;

  return (
    <>
      <title>Организации</title>
      <AdminOrgsContent page={page} search={search} />
    </>
  );
};

export default AdminOrgsPage;
