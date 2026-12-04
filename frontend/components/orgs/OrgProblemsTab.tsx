"use client";

import {Button, Center, Group, SimpleGrid, Stack, Text, TextInput} from "@mantine/core";
import {IconPlus, IconSearch} from "@tabler/icons-react";
import {useMemo, useState} from "react";
import {Link} from "react-router-dom";

import {ProblemCard} from "@/components/problems/ProblemCard";
import {RoutePagination} from "@/components/shared/Pagination";

import type {OrganizationModel, PaginationModel, ProblemsListItemModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  problems: ProblemsListItemModel[];
  pagination: PaginationModel;
  org: OrganizationModel;
};

export const OrgProblemsTab = ({
  problems,
  pagination,
  org,
}: Props): ReactNode => {
  const [searchValue, setSearchValue] = useState("");

  const filteredProblems = useMemo(
    () =>
      problems.filter((problem) =>
        problem.title?.toLowerCase().includes(searchValue.toLowerCase()),
      ),
    [problems, searchValue],
  );

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center">
        <TextInput
          placeholder="Поиск задач..."
          leftSection={<IconSearch size={16} />}
          value={searchValue}
          onChange={(event) => setSearchValue(event.currentTarget.value)}
          radius="md"
          size="md"
          style={{flex: 1}}
        />
        {org.permissions.create && (
          <Button
            component={Link}
            to={`/${org.login}/problems/new`}
            size="md"
            leftSection={<IconPlus size={18} />}
            radius="md"
          >
            Новая задача
          </Button>
        )}
      </Group>

      {filteredProblems.length === 0 ? (
        <Center py="xl">
          <Text c="dimmed">Задачи не найдены</Text>
        </Center>
      ) : (
        <SimpleGrid
          cols={{base: 1, xs: 2, sm: 2, md: 3, lg: 4, xl: 4}}
          spacing={{base: "xs", sm: "sm", md: "md"}}
        >
          {filteredProblems.map((problem) => (
            <ProblemCard
              key={problem.id}
              problem={problem}
              showEditButton={false}
            />
          ))}
        </SimpleGrid>
      )}

      {pagination.total_pages > 1 && (
        <Stack align="center">
          <RoutePagination
            pagination={pagination}
            baseUrl={`/${org.login}/problems`}
          />
        </Stack>
      )}
    </Stack>
  );
};
