import {Button, Checkbox, Center, Group, Stack, Text, TextInput} from "@mantine/core";
import {IconPlus, IconSearch} from "@tabler/icons-react";
import {useState} from "react";
import {Link, useSearchParams} from "react-router-dom";

import {BankFilters, type BankSelection, emptyBankSelection} from "@/components/problems/BankFilters";
import {ProblemsTable} from "@/components/problems/ProblemsTable";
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
  const [params, setParams] = useSearchParams();
  const [searchValue, setSearchValue] = useState(params.get("search") ?? "");
  const [ready, setReady] = useState(params.get("ready_only") === "true");
  const [filters, setFilters] = useState<BankSelection>({
    tags: params.get("tags")?.split(",") ?? [],
    exclude_tags: params.get("exclude_tags")?.split(",") ?? [],
    any_tag: params.get("any_tag") === "true",
    difficulty_min: Number(params.get("difficulty_min")) || undefined,
    difficulty_max: Number(params.get("difficulty_max")) || undefined,
  });

  const search = () => {
    const next = new URLSearchParams();
    for (const [key, value] of Object.entries({...filters, search: searchValue.trim(), ready_only: ready})) {
      if (value && String(value)) {
        next.set(key, String(value));
      }
    }
    setParams(next);
  };

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center">
        <TextInput
          placeholder="Алгоритм, название или условие"
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              search();
            }
          }}
          leftSection={<IconSearch size={16} />}
          value={searchValue}
          onChange={(event) => setSearchValue(event.currentTarget.value)}
          radius="md"
          size="md"
          style={{flex: 1}}
        />
        <Button onClick={search}>Найти</Button>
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

      <BankFilters value={filters} onChange={setFilters} />
      <Group>
        <Checkbox label="Только готовые" checked={ready} onChange={(e) => setReady(e.currentTarget.checked)} />
        <Button variant="subtle" onClick={() => {
          setSearchValue("");
          setReady(false);
          setFilters(emptyBankSelection);
          setParams({});
        }}>Сбросить</Button>
        <Text size="sm" c="dimmed">Найдено {pagination.total_items}</Text>
      </Group>
      {problems.length === 0 ? (
        <Center py="xl">
          <Text c="dimmed">Задачи не найдены</Text>
        </Center>
      ) : (
        <ProblemsTable problems={problems} />
      )}

      {pagination.total_pages > 1 && (
        <Stack align="center">
          <RoutePagination
            pagination={pagination}
            queryParams={Object.fromEntries(params)}
            baseUrl={`/${org.login}/problems`}
          />
        </Stack>
      )}
    </Stack>
  );
};
