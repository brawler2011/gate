import {Autocomplete, Button, Checkbox, Center, Group, Stack, Text} from "@mantine/core";
import {IconPlus, IconSearch} from "@tabler/icons-react";
import {useState} from "react";
import {Link, useSearchParams} from "react-router-dom";

import {BankFilters, searchMode, useBankSearch} from "@/components/problems/BankFilters";
import {ProblemsTable} from "@/components/problems/ProblemsTable";
import {RoutePagination} from "@/components/shared/Pagination";
import {type bankParams, type BankSelection, emptyBankSelection} from "@/lib/bankSearch";

import type {OrganizationModel, PaginationModel, ProblemsListItemModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  applied: ReturnType<typeof bankParams>;
  semantic: boolean;
  problems: ProblemsListItemModel[];
  pagination: PaginationModel;
  org: OrganizationModel;
};

export const OrgProblemsTab = ({
  applied, semantic, problems,
  pagination,
  org,
}: Props): ReactNode => {
  const [params, setParams] = useSearchParams();
  const {search: text, ready_only: readyOnly, ...selection} = applied;
  const [searchValue, setSearchValue] = useState(text);
  const [ready, setReady] = useState(readyOnly);
  const [filters, setFilters] = useState<BankSelection>(selection);

  const query = useBankSearch(searchValue, filters);
  const search = () => {
    if (query.error) {
      return;
    }
    const next = new URLSearchParams();
    for (const [key, value] of Object.entries({...query.params, ready_only: ready})) {
      if (value && String(value)) {
        next.set(key, String(value));
      }
    }
    setParams(next);
  };

  return (
    <Stack gap="md">
      <Group component="form" justify="space-between" align="end" onSubmit={(event) => {
        event.preventDefault();
        search();
      }}>
        <Autocomplete
          data={query.suggestions}
          filter={({options}) => options}
          renderOption={query.renderOption}
          error={query.error}
          description="tag:graphs  -tag:dp  difficulty:1400..1800"
          placeholder="Алгоритм, название или условие"
          leftSection={<IconSearch size={16} />}
          value={searchValue}
          onChange={setSearchValue}
          radius="md"
          size="md"
          style={{flex: 1}}
        />
        <Button type="submit" disabled={Boolean(query.error)}>Найти</Button>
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
        <Text size="sm" c="dimmed">{text && searchMode(semantic, applied.semantic) + " · "}{semantic ? "Рекомендаций" : "Найдено"} {pagination.total_items}</Text>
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
