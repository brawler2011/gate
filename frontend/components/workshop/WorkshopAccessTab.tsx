import {Box} from "@mantine/core";

import {ProblemMembersManagement} from "@/components/problems/ProblemMembersManagement";

import type {ReactNode} from "react";

type Props = {
  problemId: string;
};

export const WorkshopAccessTab = ({problemId}: Props): ReactNode => (
  <Box maw={960} mx="auto" w="100%">
    <ProblemMembersManagement problemId={problemId} />
  </Box>
);
