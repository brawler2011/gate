import {Button, Group, Modal, Stack, Text} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {useQueryClient} from "@tanstack/react-query";
import {useCallback, useState} from "react";
import {useNavigate} from "react-router-dom";

import {api, http} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import type {ReactNode} from "react";

interface DeleteProblemModalProps {
  opened: boolean;
  onClose: () => void;
  problem: {
    id: string;
    title: string;
  };
  onSubmit: () => Promise<void>;
}

export const useDeleteProblem = (problemId: string, orgSlug?: string): (() => Promise<void>) => {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  return useCallback(async () => {
    const {error} = await http.DELETE("/problems/{id}", {
      params: {path: {id: problemId}},
    });
    if (error) {
      notifications.show({
        title: "Ошибка",
        message: problemMessage(error, "Не удалось удалить задачу"),
        color: "red",
      });
      throw new Error(problemMessage(error, "Не удалось удалить задачу"));
    }

    notifications.show({
      title: "Успех",
      message: "Задача успешно удалена",
      color: "green",
    });

    await Promise.all([
      queryClient.invalidateQueries({queryKey: ["get", "/problems"]}),
      queryClient.invalidateQueries({queryKey: ["admin-problems"]}),
    ]);

    queryClient.removeQueries({
      queryKey: api.queryOptions("get", "/problems/{id}", {params: {path: {id: problemId}}}).queryKey,
    });
    queryClient.removeQueries({queryKey: ["problem", problemId]});
    queryClient.removeQueries({queryKey: ["problem-draft", problemId]});
    queryClient.removeQueries({queryKey: ["problem-builds", problemId]});
    queryClient.removeQueries({queryKey: ["problem-packages", problemId]});

    if (orgSlug) {
      void navigate(`/${orgSlug}/problems`, {replace: true});
    }
  }, [navigate, orgSlug, problemId, queryClient]);
};

export const DeleteProblemModal = ({
  opened,
  onClose,
  problem,
  onSubmit,
}: DeleteProblemModalProps): ReactNode => {
  const [loading, setLoading] = useState(false);

  const handleClose = () => {
    if (!loading) {
      onClose();
    }
  };

  const handleSubmit = async () => {
    try {
      setLoading(true);
      await onSubmit();
      onClose();
    } catch (error) {
      console.error("Failed to delete problem:", error);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      opened={opened}
      onClose={handleClose}
      withCloseButton={!loading}
      title="Удалить задачу"
      centered
      size="md"
      radius="md"
      overlayProps={{backgroundOpacity: 0.4}}
    >
      <Stack gap="md">
        <div>
          <Text size="sm" c="dimmed" mb={4}>
            Задача
          </Text>
          <Text size="md" fw={500}>
            {problem.title}
          </Text>
        </div>

        <Text size="sm" c="dimmed">
          Это действие нельзя отменить. Все данные задачи, включая тесты,
          решения и генераторы, будут безвозвратно удалены.
        </Text>

        <Group justify="flex-end" gap="sm">
          <Button variant="default" onClick={handleClose} disabled={loading}>
            Отмена
          </Button>
          <Button color="red" onClick={handleSubmit} loading={loading}>
            Удалить
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};
