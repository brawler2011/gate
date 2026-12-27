import {useSearchParams, Navigate} from "react-router-dom";

import {AdminProblemsContent} from "@/components/admin";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";

const AdminProblemsPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);
  const page = parsePage(searchParams.page);
  if (!page) {
    return <Navigate to="/admin/problems" replace />;
  }
  const search = searchParams.search || undefined;

  return (
    <>
      <title>Задачи</title>
      <AdminProblemsContent page={page} search={search} />
    </>
  );
};

export default AdminProblemsPage;
