import {useSearchParams, Navigate} from "react-router-dom";

import {AdminSubmissionsContent} from "@/components/admin";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";

const AdminSubmissionsPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);
  const page = parsePage(searchParams.page);
  if (!page) {
    return <Navigate to="/admin/submissions" replace />;
  }

  return (
    <>
      <title>Посылки</title>
      <AdminSubmissionsContent
        page={page}
        state={searchParams.state}
        language={searchParams.language}
        contestId={searchParams.contestId}
        problemId={searchParams.problemId}
        userId={searchParams.userId}
      />
    </>
  );
};

export default AdminSubmissionsPage;
