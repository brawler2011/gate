import {useSearchParams, Navigate} from "react-router-dom";

import {AdminContestsContent} from "@/components/admin";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";

const AdminContestsPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);
  const page = parsePage(searchParams.page);
  if (!page) {
    return <Navigate to="/admin/contests" replace />;
  }
  const search = searchParams.search || undefined;

  return (
    <>
      <title>Контесты</title>
      <AdminContestsContent page={page} search={search} />
    </>
  );
};

export default AdminContestsPage;
