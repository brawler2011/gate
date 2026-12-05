import {Button, Group, Text} from "@mantine/core";
import {IconDeviceFloppy} from "@tabler/icons-react";

import type {ReactNode} from "react";

type Props = {
  dirty: boolean;
  saving: boolean;
  disabled?: boolean;
  label?: string;
  // Without onSave the button submits the enclosing form.
  onSave?: () => void;
  onReset?: () => void;
};

export const SaveActions = ({dirty, saving, disabled, label = "Сохранить", onSave, onReset}: Props): ReactNode => (
  <Group gap="xs" wrap="nowrap">
    {dirty && (
      <Text size="xs" c="dimmed" visibleFrom="sm">
        Есть несохранённые изменения
      </Text>
    )}
    {dirty && onReset && (
      <Button variant="subtle" color="gray" disabled={saving} onClick={onReset}>
        Сбросить
      </Button>
    )}
    <Button
      type={onSave ? "button" : "submit"}
      disabled={!dirty || disabled}
      loading={saving}
      leftSection={<IconDeviceFloppy size={16} />}
      onClick={onSave}
    >
      {label}
    </Button>
  </Group>
);
