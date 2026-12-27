import {useParams} from "react-router-dom";

import {PublishedStatement} from "@/components/problems/PublishedStatement";
import {WorkshopEditor} from "@/components/workshop/WorkshopEditor";
import {api} from "@/lib/api";

import type {ReactNode} from "react";

type ProblemPageProps = {
  activeTab: string;
  title: string;
};

const ProblemPage = ({activeTab, title}: ProblemPageProps): ReactNode => {
  const params = useParams();
  const problem_id = params.problem_id as string;
  const problem = api.useQuery("get", "/problems/{id}", {params: {path: {id: problem_id}}});

  return (
    <>
      <title>{activeTab === "general" ? problem.data?.problem.title ?? "Задача" : title}</title>
      {problem.data && !problem.data.problem.permissions.read ? (
        <PublishedStatement {...problem.data} />
      ) : (
        <WorkshopEditor key={activeTab} problemId={problem_id} activeTab={activeTab} />
      )}
    </>
  );
};

export default ProblemPage;
