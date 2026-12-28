import {Button, Group, Modal, Stack, Text} from "@mantine/core";
import {useState, type ReactNode} from "react";

import {CodeEditor} from "@/components/shared/CodeEditor";
import {SaveActions} from "@/components/shared/SaveActions";
import {useWorkshopDirty} from "@/components/workshop/WorkshopContext";

type Props = {
  label: string;
  content: string;
  language?: string;
  disabled?: boolean;
  saving?: boolean;
  onSave: (content: string) => void;
  onDelete: () => void;
};

const normalizeEol = (s: string): string => s.replace(/\r\n?/g, "\n");

export const SourceEditor = ({label, content, language, disabled, saving, onSave, onDelete}: Props): ReactNode => {
  const normalizedContent = normalizeEol(content);
  const [text, setText] = useState(normalizedContent);
  const [confirming, setConfirming] = useState(false);
  const dirty = text !== normalizedContent;
  useWorkshopDirty(`source:${label}`, dirty);

  const handleSave = () => {
    if (!disabled && !saving && dirty) {
      onSave(text);
    }
  };

  return (
    <Stack gap="xs">
      <Group justify="space-between" wrap="nowrap" gap="xs">
        <Group gap={6} wrap="nowrap">
          <Text ff="monospace" size="sm" fw={600}>
            {label}
          </Text>
          {dirty && (
            <Text size="xs" c="orange" fw={500}>
              •
            </Text>
          )}
        </Group>
        <Group gap="xs" wrap="nowrap">
          <Button size="xs" variant="subtle" color="red" disabled={disabled} onClick={() => setConfirming(true)}>
            Удалить
          </Button>
          <SaveActions
            dirty={dirty}
            saving={saving ?? false}
            disabled={disabled}
            onSave={handleSave}
            onReset={() => setText(normalizedContent)}
          />
        </Group>
      </Group>
      <CodeEditor
        value={text}
        onChange={setText}
        language={language ?? label}
        readOnly={disabled}
        minHeight={360}
        maxHeight={680}
        onSave={handleSave}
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
