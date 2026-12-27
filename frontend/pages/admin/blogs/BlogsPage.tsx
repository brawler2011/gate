import {useSearchParams, Navigate} from "react-router-dom";

import {AdminBlogsContent} from "@/components/admin";
import {parsePage} from "@/lib/lib";

import type {ReactNode} from "react";

const AdminBlogsPage = (): ReactNode => {
  const [urlSearch] = useSearchParams();
  const searchParams = Object.fromEntries(urlSearch);
  const page = parsePage(searchParams.page);
  if (!page) {
    return <Navigate to="/admin/blogs" replace />;
  }

  return (
    <>
      <title>Блог</title>
      <AdminBlogsContent page={page} />
    </>
  );
};

export default AdminBlogsPage;
