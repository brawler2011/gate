import {Box, Button, Center, Group, Input, Stack, Text} from "@mantine/core";
import {IconPlus, IconSearch} from "@tabler/icons-react";
import {useCallback, useEffect, useRef, useState} from "react";
import {useNavigate, useSearchParams} from "react-router-dom";

import {ContestsTable} from "@/components/contests/ContestsTable";
import {ContestFoldersPanel} from "@/components/orgs/ContestFoldersPanel";
import {OrgJoinButton} from "@/components/orgs/OrgJoinButton";
import {RoutePagination} from "@/components/shared/Pagination";
import {CreateContestModal} from "@/components/workshop/CreateContestModal";

import type {ContestModel, OrganizationModel, PaginationModel} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type Props = {
  contests: ContestModel[];
  pagination: PaginationModel;
  org: OrganizationModel;
  isAuthenticated: boolean;
  isMember: boolean;
  search?: string;
  selectedFolderId?: string | null;
};

export const OrgContestsTab = ({
  contests,
  pagination,
  org,
  isAuthenticated,
  isMember,
  search = "",
  selectedFolderId = null,
}: Props): ReactNode => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const searchTimeoutRef = useRef<NodeJS.Timeout | undefined>(undefined);
  const [searchValue, setSearchValue] = useState(search);
  const [createOpened, setCreateOpened] = useState(false);

  useEffect(() => {
    setSearchValue(search);
  }, [search]);

  const updateURL = useCallback(
    (nextSearch: string) => {
      const currentSearch = searchParams.get("search") || "";
      if (nextSearch === currentSearch) {
        return;
      }

      const params = new URLSearchParams(searchParams.toString());
      params.delete("tab");
      params.delete("page");
      if (nextSearch) {
        params.set("search", nextSearch);
      } else {
        params.delete("search");
      }

      navigate(`/${org.login}?${params.toString()}`);
    },
    [org.login, navigate, searchParams],
  );

  useEffect(() => {
    if (searchTimeoutRef.current) {
      clearTimeout(searchTimeoutRef.current);
    }

    searchTimeoutRef.current = setTimeout(() => {
      updateURL(searchValue);
    }, 300);

    return () => {
      if (searchTimeoutRef.current) {
        clearTimeout(searchTimeoutRef.current);
      }
    };
  }, [searchValue, updateURL]);

  const handleSelectFolder = useCallback(
    (folderId: string | null) => {
      const params = new URLSearchParams(searchParams.toString());
      params.delete("page");
      if (folderId) {
        params.set("folder", folderId);
      } else {
        params.delete("folder");
      }
      const qs = params.toString();
      navigate(qs ? `/${org.login}?${qs}` : `/${org.login}`);
    },
    [org.login, navigate, searchParams],
  );

  let emptyMessage = "В организации пока нет контестов";
  if (search) {
    emptyMessage = "Контесты по вашему запросу не найдены";
  } else if (selectedFolderId) {
    emptyMessage = "В этой папке пока нет контестов";
  }

  return (
    <Group align="flex-start" gap="md" wrap="wrap">
      <Box w={{base: "100%", md: 260}}>
        <ContestFoldersPanel
          org={org}
          selectedFolderId={selectedFolderId}
          onSelectFolder={handleSelectFolder}
        />
      </Box>

      <Stack gap="md" style={{flex: 1, minWidth: 0}}>
        <Group justify="space-between" align="center">
          <Input
            placeholder="Поиск контестов..."
            leftSection={<IconSearch size={16} />}
            value={searchValue}
            onChange={(event) => setSearchValue(event.currentTarget.value)}
            radius="md"
            size="md"
            style={{flex: 1}}
          />
          <Group gap="sm">
            <OrgJoinButton org={org} isAuthenticated={isAuthenticated} isMember={isMember} />
            {org.permissions.create && (
              <Button
                title="Создать новый контест"
                onClick={() => setCreateOpened(true)}
                size="md"
                leftSection={<IconPlus size={18} />}
                radius="md"
              >
                Создать контест
              </Button>
            )}
          </Group>
        </Group>

        {contests.length === 0 ? (
          <Center py="xl">
            <Text c="dimmed">{emptyMessage}</Text>
          </Center>
        ) : (
          <ContestsTable contests={contests} />
        )}

        {pagination.total_pages > 1 && (
          <Center>
            <RoutePagination
              pagination={pagination}
              baseUrl={`/${org.login}`}
              queryParams={{search, ...(selectedFolderId ? {folder: selectedFolderId} : {})}}
            />
          </Center>
        )}

        <CreateContestModal
          opened={createOpened}
          onClose={() => setCreateOpened(false)}
          orgs={[org]}
          defaultOrgId={org.id}
          lockOrganization
          folderId={selectedFolderId}
        />
      </Stack>
    </Group>
  );
};
