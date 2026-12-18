import {Anchor, Badge, Center, Stack, Table, Tabs, Text} from "@mantine/core";
import {IconTrophy} from "@tabler/icons-react";
import {Link} from "react-router-dom";

import tableClasses from "@/components/shared/DataTable.module.css";
import {RoutePagination} from "@/components/shared/Pagination";
import {TimeBeautify} from "@/lib/lib";

import type {ContestModel, PaginationModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type ProfileContestsProps = {
  username: string;
  contests: ContestModel[];
  contestsPagination?: PaginationModel;
  contestsPage: number;
};

export const ProfileContests = ({
  username,
  contests,
  contestsPagination,
  contestsPage,
}: ProfileContestsProps): ReactNode => {
  return (
    <Tabs defaultValue="contests">
      <Tabs.List>
        <Tabs.Tab value="contests" leftSection={<IconTrophy size={16} />}>
          Контесты
        </Tabs.Tab>
      </Tabs.List>

      <Tabs.Panel value="contests" pt="md">
        {contests.length > 0 ? (
          <>
            <div className={tableClasses.tableContainer}>
              <Table className={tableClasses.table}>
                <Table.Thead className={tableClasses.thead}>
                  <Table.Tr>
                    <Table.Th>Название</Table.Th>
                    <Table.Th>Видимость</Table.Th>
                    <Table.Th>Дата создания</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody className={tableClasses.tbody}>
                  {contests.map((contest) => (
                    <Table.Tr key={contest.id}>
                      <Table.Td>
                        <Anchor component={Link} to={`/${contest.organization_login}/${contest.login || contest.id}`} size="sm">
                          {contest.title}
                        </Anchor>
                      </Table.Td>
                      <Table.Td>
                        <Badge
                          color={contest.visibility === "public" ? "green" : "gray"}
                          variant="light"
                          size="sm"
                        >
                          {contest.visibility}
                        </Badge>
                      </Table.Td>
                      <Table.Td>
                        <Text size="sm" c="dimmed">
                          {TimeBeautify(contest.created_at)}
                        </Text>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </div>
            {contestsPagination && contestsPagination.total_pages > 1 && (
              <Stack align="center" mt="md">
                <RoutePagination
                  pagination={{...contestsPagination, page: contestsPage}}
                  baseUrl={`/@${username}`}
                  queryParams={{contestsPage}}
                />
              </Stack>
            )}
          </>
        ) : (
          <Center py="xl">
            <Stack align="center" gap="sm">
              <IconTrophy size={40} style={{opacity: 0.3}} />
              <Text c="dimmed">Нет публичных контестов</Text>
            </Stack>
          </Center>
        )}
      </Tabs.Panel>
    </Tabs>
  );
};
