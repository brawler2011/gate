import {Button, Group, Modal, Stack, Text, Textarea} from "@mantine/core";
import {useState} from "react";

import {SaveActions} from "@/components/shared/SaveActions";

import type {ReactNode} from "react";

type Props = {
  label: string;
  content: string;
  disabled?: boolean;
  saving?: boolean;
  onSave: (content: string) => void;
  onDelete: () => void;
};

export const SourceEditor = ({label, content, disabled, saving, onSave, onDelete}: Props): ReactNode => {
  const [text, setText] = useState(content);
  const [confirming, setConfirming] = useState(false);
  return (
    <Stack gap="sm">
      <Group justify="space-between" wrap="nowrap" gap="xs">
        <Text ff="monospace" size="sm" fw={600}>
          {label}
        </Text>
        <Group gap="xs" wrap="nowrap">
          <Button variant="subtle" color="red" disabled={disabled} onClick={() => setConfirming(true)}>
            Удалить
          </Button>
          <SaveActions
            dirty={text !== content}
            saving={saving ?? false}
            disabled={disabled}
            onSave={() => onSave(text)}
            onReset={() => setText(content)}
          />
        </Group>
      </Group>
      <Textarea
        value={text}
        onChange={(e) => setText(e.currentTarget.value)}
        autosize
        minRows={16}
        maxRows={36}
        spellCheck={false}
        styles={{input: {fontFamily: "var(--mantine-font-family-monospace)", fontSize: "var(--mantine-font-size-sm)", whiteSpace: "pre"}}}
      />
      <Modal opened={confirming} onClose={() => setConfirming(false)} title="Удалить файл?" centered>
        <Stack>
          <Text size="sm">{label} будет удалён из черновика.</Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setConfirming(false)}>
              Отмена
            </Button>
            <Button
              color="red"
              onClick={() => {
                setConfirming(false);
                onDelete();
              }}
            >
              Удалить
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Stack>
  );
};
