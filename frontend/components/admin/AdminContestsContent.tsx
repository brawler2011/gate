import {Center, Container, Skeleton, Stack, Text, Title} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useQuery} from "@tanstack/react-query";
import {useState} from "react";

import {RoutePagination} from '@/components/shared/Pagination';
import {StatusMessage} from '@/components/shared/StatusMessage';
import {UrlSearchInput} from "@/components/shared/UrlSearchInput";
import {http, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {AdminContestsTable} from "./AdminContestsTable";

import type {ReactNode} from "react";

type AdminContestsContentProps = {
  page: number;
  search?: string;
};

export const AdminContestsContent = ({page, search}: AdminContestsContentProps): ReactNode => {
  const [statusMessage, setStatusMessage] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);

  const {data, error, isLoading, refetch: mutate} = useQuery({
    queryKey: ["admin-contests", page, search],
    queryFn: () =>
      unwrap(
        http.GET("/contests", {
          params: {
            query: {page, pageSize: 10, search},
          },
        }),
      ),
  });

  const contests = data?.contests || [];
  const pagination = data?.pagination || {page_size: 50, total_items: 0, total_pages: 0, page: page};

  const handleDeleteContest = async (contest: {id: string; organization_login: string; login: string}) => {
    const {error: err} = await http.DELETE("/contests/{contest_id}", {
      params: {path: {contest_id: contest.id}},
    });

    if (err) {
      console.error("Error deleting contest:", err);
      notifications.show({
        title: "Ошибка",
        message: problemMessage(err, "Не удалось удалить контест"),
        color: "red",
      });
      throw new Error(problemMessage(err));
    }

    setStatusMessage({
      type: "success",
      message: "Контест успешно удалён",
    });
    mutate();
  };

  if (error) {
    return (
      <Container size="xl" pb="md">
        <Center>
          <Stack align="center">
            <Title order={2}>Ошибка при загрузке контестов</Title>
            <Text c="dimmed">Не удалось загрузить контесты</Text>
          </Stack>
        </Center>
      </Container>
    );
  }

  const totalPages = pagination.total_pages || 1;
  const queryParams: Record<string, string | number | undefined> = {};
  if (search) {
    queryParams.search = search;
  }

  return (
    <Container size="xl" pb="md">
      <Stack gap="md">
        <UrlSearchInput placeholder="Поиск контестов..." maxWidth={400} />

        {isLoading && (
          <Stack gap="sm">
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
            <Skeleton height={35} radius="sm" />
          </Stack>
        )}
        {!isLoading && contests.length === 0 && (
          <Center py="xl">
            <Text c="dimmed">Контесты не найдены</Text>
          </Center>
        )}
        {!isLoading && contests.length > 0 && (
          <>
            <AdminContestsTable
              contests={contests}
              onDeleteContest={handleDeleteContest}
            />
            {totalPages > 1 && (
              <Stack align="center" gap="md">
                <RoutePagination
                  pagination={pagination}
                  baseUrl="/admin/contests"
                  queryParams={queryParams}
                />
              </Stack>
            )}
          </>
        )}
      </Stack>

      <StatusMessage
        type={statusMessage?.type || "success"}
        message={statusMessage?.message || ""}
        opened={!!statusMessage}
        onClose={() => setStatusMessage(null)}
      />
    </Container>
  );
};
