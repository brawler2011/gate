import {Container} from "@mantine/core";
import {Navigate, useParams} from "react-router-dom";

import {ContestMonitorTable} from "@/components/contests";
import {QueryState} from "@/components/shared/QueryState";
import {useContestData} from "@/hooks/useContestData";

import type {ReactNode} from "react";

const Page = (): ReactNode => {
  const {slug, contestLogin} = useParams() as {slug: string; contestLogin: string};
  const contestQuery = useContestData(slug, contestLogin);
  if (!contestQuery.data) {
    return <QueryState error={contestQuery.error} />;
  }
  const contest = contestQuery.data.response.contest;
  if (!contest.permissions.view_scoreboard) {
    return <Navigate to={`/${slug}/${contestLogin}`} replace />;
  }
  return (
    <Container size="lg" pb="md">
      <title>Монитор</title>
      <ContestMonitorTable
        orgLogin={slug}
        contestLogin={contestLogin}
        contestId={contest.id}
        isManager={contest.permissions.manage}
        allowVirtual={contest.allow_virtual}
        phaseTimes={[contest.start_time, contest.end_time, contest.unfreeze_time]}
      />
    </Container>
  );
};

export default Page;
