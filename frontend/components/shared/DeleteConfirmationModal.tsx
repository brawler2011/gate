import {Button, Group, Modal, Stack, Text} from "@mantine/core";
import {useState} from "react";

import type {ReactNode} from "react";

interface DeleteConfirmationModalProps {
  opened: boolean;
  onClose: () => void;
  onSubmit: () => Promise<void>;
  title: string;
  label: string;
  name: string;
  warning: string;
  lockWhileSubmitting?: boolean;
}

export const DeleteConfirmationModal = ({
  opened,
  onClose,
  onSubmit,
  title,
  label,
  name,
  warning,
  lockWhileSubmitting = false,
}: DeleteConfirmationModalProps): ReactNode => {
  const [loading, setLoading] = useState(false);
  const locked = loading && lockWhileSubmitting;

  const handleSubmit = async () => {
    try {
      setLoading(true);
      await onSubmit();
      onClose();
    } catch (error) {
      console.error("Deletion failed:", error);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      opened={opened}
      onClose={onClose}
      withCloseButton={!locked}
      closeOnEscape={!locked}
      closeOnClickOutside={!locked}
      title={title}
      centered
      size="md"
      radius="md"
      overlayProps={{backgroundOpacity: 0.4}}
    >
      <Stack gap="md">
        <div>
          <Text size="sm" c="dimmed" mb={4}>
            {label}
          </Text>
          <Text size="md" fw={500}>
            {name}
          </Text>
        </div>

        <Text size="sm" c="dimmed">
          Это действие нельзя отменить. {warning}
        </Text>

        <Group justify="flex-end" gap="sm">
          <Button variant="default" onClick={onClose} disabled={loading}>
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
