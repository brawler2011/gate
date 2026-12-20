import {Box, Table, Text} from "@mantine/core";
import {useNavigate} from "react-router-dom";

import classes from "@/components/shared/DataTable.module.css";

import type {ProblemsListItemModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

const timeLimit = (ms: number | null): string => {
  if (ms === null) {
    return "по решениям";
  }
  return ms % 1000 === 0 ? `${ms / 1000} сек` : `${ms} мс`;
};

export const ProblemsTable = ({problems}: {problems: ProblemsListItemModel[]}): ReactNode => {
  const navigate = useNavigate();

  return (
    <Box className={classes.tableContainer}>
      <Table className={classes.table}>
        <Table.Thead className={classes.thead}>
          <Table.Tr>
            <Table.Th style={{width: "40%"}}>Название</Table.Th>
            <Table.Th style={{width: "20%"}}>Время</Table.Th>
            <Table.Th style={{width: "20%"}}>Память</Table.Th>
            <Table.Th style={{width: "20%"}}>Дата создания</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody className={`${classes.tbody} ${classes.tbodyClickable}`}>
          {problems.map((problem) => (
            <Table.Tr key={problem.id} onClick={() => navigate(`/${problem.organization_login}/problems/${problem.id}`)}>
              <Table.Td>
                <Text className={classes.titleCell} lineClamp={1}>
                  {problem.title}
                </Text>
                {(problem.difficulty || Boolean(problem.tags?.length) || problem.origin) && (
                  <Text size="xs" c="dimmed" lineClamp={2}>
                    {[problem.difficulty, ...problem.tags ?? [], problem.origin?.name, problem.origin?.id].filter(Boolean).join(" · ")}
                  </Text>
                )}
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>{timeLimit(problem.time_limit)}</Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>{problem.memory_limit} МБ</Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>
                  {new Date(problem.created_at).toLocaleDateString("ru-RU")}
                </Text>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Box>
  );
};
