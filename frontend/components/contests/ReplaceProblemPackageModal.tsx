import {Button, Center, Loader, Modal, Select, Stack, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useInfiniteQuery} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";

import {api, unwrap} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

export type ReplacePackageTarget = {
  problemId: string;
  title: string;
};

interface ReplaceProblemPackageModalProps {
  contestId: string;
  target: ReplacePackageTarget | null;
  onClose: () => void;
  onReplaced: () => void;
}

export const ReplaceProblemPackageModal = ({
  contestId,
  target,
  onClose,
  onReplaced,
}: ReplaceProblemPackageModalProps): ReactNode => {
  const [selectedPackageId, setSelectedPackageId] = useState<string | null>(null);
  const [replacing, setReplacing] = useState(false);

  const packageHistory = useInfiniteQuery({
    queryKey: ["contest-package-history", target?.problemId],
    enabled: !!target,
    initialPageParam: 1,
    queryFn: ({pageParam}) => unwrap(api.GET("/problems/{id}/packages", {
      params: {path: {id: target!.problemId}, query: {page: pageParam, pageSize: 50}},
    })),
    getNextPageParam: (last) => last.pagination.page < last.pagination.total_pages
      ? last.pagination.page + 1 : undefined,
  });

  const loadingPackages = !!target && packageHistory.isPending;
  const availablePackages = [...new Map((packageHistory.data?.pages.flatMap((p) => p.packages) ?? [])
    .map((p) => [p.id, {value: p.id, label: `Ревизия ${p.revision} · ${p.package_hash.slice(0, 8)} (${new Date(p.created_at).toLocaleString("ru-RU")})`}])).values()];

  const effectivePackageId = selectedPackageId ?? availablePackages[0]?.value ?? null;

  const handleClose = () => {
    setSelectedPackageId(null);
    onClose();
  };

  const handleConfirm = async () => {
    if (!target || !effectivePackageId) {
      return;
    }
    setReplacing(true);
    const {error} = await api.POST("/contests/{contest_id}/problems", {
      params: {
        path: {contest_id: contestId},
        query: {
          problem_id: target.problemId,
          package_id: effectivePackageId,
        },
      },
    });
    setReplacing(false);

    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось обновить пакет задачи"),
        color: "red",
      });
      return;
    }

    notifications.show({
      title: "Успешно",
      message: "Пакет задачи обновлён на контесте",
      color: "green",
    });
    handleClose();
    onReplaced();
  };

  return (
    <Modal
      opened={!!target}
      onClose={handleClose}
      title={`Заменить пакет — ${target?.title ?? ""}`}
      centered
      size="sm"
    >
      <Stack gap="md">
        {loadingPackages && (
          <Center py="md">
            <Loader size="sm" />
          </Center>
        )}
        {packageHistory.error && <Text c="red">Не удалось загрузить пакеты задачи: {packageHistory.error.message}</Text>}
        {!loadingPackages && !packageHistory.error && availablePackages.length === 0 && (
          <Text size="sm" c="dimmed">
            Среди загруженных версий нет готовых пакетов.
          </Text>
        )}
        {!loadingPackages && availablePackages.length > 0 && (
          <>
            <Select
              label="Выберите версию пакета"
              data={availablePackages}
              value={effectivePackageId}
              onChange={setSelectedPackageId}
            />
            <Button
              loading={replacing}
              onClick={handleConfirm}
              disabled={!effectivePackageId}
            >
              Обновить пакет на контесте
            </Button>
          </>
        )}
        {(packageHistory.hasNextPage || packageHistory.error) && (
          <Button
            variant="light"
            loading={packageHistory.isFetchingNextPage || packageHistory.isFetching}
            onClick={() => packageHistory.error && !packageHistory.data
              ? void packageHistory.refetch() : void packageHistory.fetchNextPage()}
          >
            {packageHistory.error ? "Повторить загрузку" : "Ещё"}
          </Button>
        )}
      </Stack>
    </Modal>
  );
};
