import {Box, Table, Text} from "@mantine/core";
import {useNavigate} from "react-router-dom";

import classes from "@/components/shared/DataTable.module.css";

import type {ContestModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type ContestsTableProps = {
  contests: ContestModel[];
};

export const ContestsTable = ({contests}: ContestsTableProps): ReactNode => {
  const navigate = useNavigate();

  return (
    <Box className={classes.tableContainer}>
      <Table className={classes.table}>
        <Table.Thead className={classes.thead}>
          <Table.Tr>
            <Table.Th style={{width: "52%"}}>Название</Table.Th>
            <Table.Th style={{width: "14%"}}>Участники</Table.Th>
            <Table.Th style={{width: "14%"}}>Задачи</Table.Th>
            <Table.Th style={{width: "20%"}}>Дата создания</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody className={`${classes.tbody} ${classes.tbodyClickable}`}>
          {contests.map((contest: ContestModel) => (
            <Table.Tr
              key={contest.id}
              onClick={() => navigate(`/${contest.organization_login}/${contest.login}`)}
            >
              <Table.Td>
                <Text className={classes.titleCell} lineClamp={1}>
                  {contest.title}
                </Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>0</Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>0</Text>
              </Table.Td>
              <Table.Td>
                <Text className={classes.metaCell}>
                  {new Date(contest.created_at).toLocaleDateString("ru-RU")}
                </Text>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Box>
  );
};
