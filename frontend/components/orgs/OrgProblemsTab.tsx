import {Autocomplete, Box, Button, Checkbox, Center, Drawer, Group, Paper, Stack, Text} from "@mantine/core";
import {useMediaQuery} from "@mantine/hooks";
import {IconPlus, IconSearch} from "@tabler/icons-react";
import {useState} from "react";
import {Link, useLocation, useSearchParams} from "react-router-dom";

import {BankFilters, searchMode, useBankSearch} from "@/components/problems/BankFilters";
import {ProblemsTable} from "@/components/problems/ProblemsTable";
import {RoutePagination} from "@/components/shared/Pagination";
import {bankParams, type BankSelection} from "@/lib/bankSearch";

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

  const mobile = useMediaQuery("(max-width: 48em)");
  const [opened, setOpened] = useState(false);
  const location = useLocation();
  const [lastKey, setLastKey] = useState(location.key);
  const [pending, setPending] = useState<string | null>(null);

  // A loader finishing our own navigation must not overwrite edits made while it ran.
  if (lastKey !== location.key) {
    setLastKey(location.key);
    if (pending !== params.toString()) {
      setSearchValue(text);
      setFilters(selection);
      setReady(readyOnly);
    }
    setPending(null);
  }

  const navigate = (next: URLSearchParams) => {
    const {search, ready_only, ...updated} = bankParams(Object.fromEntries(next));
    setSearchValue(search);
    setReady(ready_only);
    setFilters(updated);
    setPending(next.toString());
    setParams(next);
    setOpened(false);
  };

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
    navigate(next);
  };

  const active = filters.tags.length + filters.exclude_tags.length +
    [filters.difficulty_min, filters.difficulty_max, filters.any_tag, filters.semantic, ready].filter(Boolean).length;
  const sidebar = (
    <Stack gap="sm">
      <Group justify="space-between">
        <Text fw={600}>Фильтры</Text>
        <Button size="xs" variant="subtle" onClick={() => navigate(new URLSearchParams())}>Сбросить</Button>
      </Group>
      <BankFilters value={filters} onChange={setFilters} />
      <Checkbox label="Только готовые" checked={ready} onChange={(e) => setReady(e.currentTarget.checked)} />
      {mobile && <Button onClick={search} disabled={Boolean(query.error)}>Применить</Button>}
    </Stack>
  );

  return (
    <Stack gap="md">
      <Group component="form" gap="xs" align="start" onSubmit={(event) => {
        event.preventDefault();
        search();
      }}>
        <Autocomplete
          data={query.suggestions}
          filter={({options}) => options}
          renderOption={query.renderOption}
          error={query.error}
          aria-label="Поиск по названию, условию или тегам"
          placeholder="Название, условие или tag:graphs -tag:dp difficulty:1400..1800"
          leftSection={<IconSearch size={16} />}
          value={searchValue}
          onChange={setSearchValue}
          radius="md"
          size="md"
          style={{flex: mobile ? "1 0 100%" : 1, minWidth: 0}}
        />
        <Button type="submit" disabled={Boolean(query.error)} size="md" radius="md" w={170} flex={mobile ? 1 : undefined}>Найти</Button>
        {org.permissions.create && (
          <Button component={Link} to={`/${org.login}/problems/new`} size="md" radius="md" w={170}
            flex={mobile ? 1 : undefined} px="xs" leftSection={mobile ? undefined : <IconPlus size={18} />}>
            Новая задача
          </Button>
        )}
      </Group>
      {mobile && <>
        <Button variant="light" onClick={() => setOpened(true)}>Фильтры{active > 0 && ` · ${active}`}</Button>
        <Drawer opened={opened} onClose={() => setOpened(false)} title="Поиск задач">{sidebar}</Drawer>
      </>}
      <Group align="start" wrap="nowrap">
        {!mobile && <Paper withBorder radius="md" p="md" w={276} style={{flexShrink: 0}}>{sidebar}</Paper>}
        <Box flex={1} miw={0}>
          <Stack gap="sm">
            <Text size="sm" c="dimmed">{text && searchMode(semantic, applied.semantic) + " · "}{semantic ? "Рекомендаций" : "Найдено"} {pagination.total_items}</Text>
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
        </Box>
      </Group>
    </Stack>
  );
};
