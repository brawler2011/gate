import {Center, Container, Stack, Text, Title} from "@mantine/core";
import {IconClock, IconFileText} from "@tabler/icons-react";
import {useEffect, useState} from "react";
import {useParams} from "react-router-dom";

import {ContestCountdown} from "@/components/contests/ContestCountdown";
import {ContestJoinButton} from "@/components/contests/ContestJoinButton";
import {QueryState} from "@/components/shared/QueryState";
import {useContestData} from "@/hooks/useContestData";

import {ContestProblemsTable} from "./ContestProblemsTable";

import type {ContestModel, ContestProblemListItemModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type ContestProps = {
  contest: ContestModel;
  orgLogin: string;
  problems: Array<ContestProblemListItemModel>;
  isManager: boolean;
  isAuthenticated: boolean;
  hasAccess: boolean;
};

const Contest = ({contest, orgLogin, problems, isManager, isAuthenticated, hasAccess}: ContestProps) => {
  const [now, setNow] = useState(() => Date.now());
  const startMs = contest.start_time ? Date.parse(contest.start_time) : null;
  const hasStarted = startMs !== null && Number.isFinite(startMs) && startMs <= now;
  const isWaiting = !isManager && !hasStarted;

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const sync = () => {
      const current = Date.now();
      setNow(current);
      if (startMs !== null && Number.isFinite(startMs) && startMs > current) {
        timer = setTimeout(sync, Math.min(startMs - current, 2_147_483_647));
      }
    };
    sync();
    return () => {
      if (timer) {
        clearTimeout(timer);
      }
    };
  }, [startMs]);

  return (
    <Container size="lg" pb={{base: "md", sm: "lg", md: "xl"}}>
      <ContestJoinButton
        contest={contest}
        orgLogin={orgLogin}
        isAuthenticated={isAuthenticated}
        hasAccess={hasAccess || isManager}
      />
      {isWaiting && contest.start_time && (
        <ContestCountdown startTime={contest.start_time} title={contest.title} />
      )}
      {isWaiting && !contest.start_time && (
        <Center py={{base: "xl", md: "3xl"}} style={{minHeight: "300px"}}>
          <Stack gap="sm" align="center">
            <IconClock size={40} stroke={1.5} style={{color: "var(--mantine-color-dimmed)", opacity: 0.5}} />
            <Title order={2} c="dimmed" size="h3" fw={600} ta="center">
              Контест ещё не начался
            </Title>
            <Text c="dimmed" size="sm" ta="center">
              Время начала пока не назначено организатором
            </Text>
          </Stack>
        </Center>
      )}
      {!isWaiting && problems.length === 0 && (
        <Center py={{base: "xl", md: "3xl"}}>
          <Stack gap="sm" align="center">
            <IconFileText size={40} stroke={1.5} style={{color: "var(--mantine-color-dimmed)", opacity: 0.5}} />
            <Text c="dimmed" size="md" fw={500}>
              Нет задач в контесте
            </Text>
          </Stack>
        </Center>
      )}
      {!isWaiting && problems.length > 0 && (
        <ContestProblemsTable
          contest={contest}
          orgLogin={orgLogin}
          problems={problems}
          isManager={isManager}
          isAuthenticated={isAuthenticated}
          canDownloadPdfs={contest.permissions.download_pdfs}
        />
      )}
    </Container>
  );
};

const Page = (): ReactNode => {
  const params = useParams() as {slug: string; contestLogin: string};
  const {slug, contestLogin} = params;
  const routeQuery = useContestData(slug, contestLogin);
  if (!routeQuery.data) {
    return <QueryState error={routeQuery.error} />;
  }
  const {response, user} = routeQuery.data;
  const isManager = response.contest.permissions.manage;
  const hasAccess = Boolean(response.my_role) || response.contest.permissions.list_own_submissions;
  return (
    <>
      <title>{response.contest.title}</title>
      <Contest
        contest={response.contest}
        orgLogin={slug}
        problems={response.problems || []}
        isManager={isManager}
        isAuthenticated={Boolean(user)}
        hasAccess={hasAccess}
      />
    </>
  );
};

export default Page;
