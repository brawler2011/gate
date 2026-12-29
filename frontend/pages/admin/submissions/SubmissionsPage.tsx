import {useSearchParams} from "react-router-dom";

import {AdminSubmissionsContent} from "@/components/admin";

import type {ReactNode} from "react";

const AdminSubmissionsPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);

  return (
    <>
      <title>Посылки</title>
      <AdminSubmissionsContent
        cursor={searchParams.cursor}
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
