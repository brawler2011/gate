import {
  ActionIcon,
  Badge,
  Button,
  Card,
  Group,
  Select,
  Stack,
  Table,
  Text,
  Textarea,
  TextInput,
} from "@mantine/core";
import {notifications} from "@mantine/notifications";
import {IconPlus, IconTrash} from "@tabler/icons-react";
import {useQueryClient} from "@tanstack/react-query";
import {useState, type ReactNode} from "react";

import {http} from "@/lib/api";

import type {
  IntegrityReference,
  IntegrityReferenceKind,
} from "@/contracts/core/v1/schema";

type ProblemOption = {
  id: string;
  code: string;
  title: string;
};

type IntegrityReferencesTabProps = {
  contestId: string;
  problems: ProblemOption[];
  references: IntegrityReference[];
};

const KIND_LABELS: Record<IntegrityReferenceKind, string> = {
  ai: "ИИ-решение",
  author: "Авторское",
  template: "Шаблон",
};

const KIND_COLORS: Record<IntegrityReferenceKind, string> = {
  ai: "violet",
  author: "blue",
  template: "gray",
};

const LANGUAGE_OPTIONS = [
  {value: "cpp", label: "C++"},
  {value: "python", label: "Python 3"},
  {value: "java", label: "Java"},
  {value: "csharp", label: "C#"},
  {value: "go", label: "Go"},
  {value: "rust", label: "Rust"},
  {value: "c", label: "C"},
];

export const IntegrityReferencesTab = ({
  contestId,
  problems,
  references,
}: IntegrityReferencesTabProps): ReactNode => {
  const queryClient = useQueryClient();
  const [problemId, setProblemId] = useState<string>(problems[0]?.id ?? "");
  const effectiveProblemId = problemId || problems[0]?.id || "";
  const [label, setLabel] = useState("");
  const [sourceKind, setSourceKind] = useState<IntegrityReferenceKind>("ai");
  const [language, setLanguage] = useState("cpp");
  const [code, setCode] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const problemById = new Map(problems.map((p) => [p.id, p]));

  const invalidateRefs = async (): Promise<void> => {
    await queryClient.invalidateQueries({
      queryKey: ["get", "/contests/{contest_id}/integrity/references"],
    });
  };

  const handleCreate = async (): Promise<void> => {
    if (!effectiveProblemId || !label.trim() || !code.trim()) {
      notifications.show({
        color: "yellow",
        title: "Заполните поля",
        message: "Укажите задачу, название эталона и исходный код.",
      });
      return;
    }
    setSubmitting(true);
    const {error} = await http.POST("/contests/{contest_id}/integrity/references", {
      params: {path: {contest_id: contestId}},
      body: {
        problem_id: effectiveProblemId,
        label: label.trim(),
        source_kind: sourceKind,
        language,
        code,
      },
    });
    setSubmitting(false);
    if (error) {
      notifications.show({
        color: "red",
        title: "Ошибка сохранения",
        message: error.detail || "Не удалось добавить эталонное решение.",
      });
      return;
    }
    setLabel("");
    setCode("");
    notifications.show({
      color: "green",
      title: "Эталон добавлен",
      message: "Решение будет участвовать в кластеризации при следующем запуске проверки.",
    });
    await invalidateRefs();
  };

  const handleDelete = async (referenceId: string): Promise<void> => {
    const {error} = await http.DELETE(
      "/contests/{contest_id}/integrity/references/{reference_id}",
      {
        params: {path: {contest_id: contestId, reference_id: referenceId}},
      },
    );
    if (error) {
      notifications.show({
        color: "red",
        title: "Ошибка удаления",
        message: error.detail || "Не удалось удалить эталонное решение.",
      });
      return;
    }
    await invalidateRefs();
  };

  return (
    <Stack gap="md">
      <Card withBorder radius="md" p="md">
        <Stack gap="sm">
          <Text fw={600}>Добавить виртуального участника (ИИ-решение или эталон)</Text>
          <Text size="sm" c="dimmed">
            Добавьте решения популярных нейросетей (DeepSeek, GPT, Gemini и др.), авторские решения
            или стартовые шаблоны. Решения ИИ и авторов участвуют в кластеризации, а шаблоны
            автоматически исключаются как общий boilerplate.
          </Text>
          <Group grow align="flex-end">
            <Select
              label="Задача"
              data={problems.map((p) => ({value: p.id, label: `${p.code}. ${p.title}`}))}
              value={effectiveProblemId}
              onChange={(val) => {
                if (val) {
                  setProblemId(val);
                }
              }}
            />
            <TextInput
              label="Метка модели / источника"
              placeholder="Например: DeepSeek-V4 или GPT-Luna"
              value={label}
              onChange={(e) => setLabel(e.currentTarget.value)}
            />
            <Select
              label="Тип"
              data={[
                {value: "ai", label: "ИИ-решение"},
                {value: "author", label: "Авторское"},
                {value: "template", label: "Шаблон"},
              ]}
              value={sourceKind}
              onChange={(val) => {
                if (val === "ai" || val === "author" || val === "template") {
                  setSourceKind(val);
                }
              }}
            />
            <Select
              label="Язык"
              data={LANGUAGE_OPTIONS}
              value={language}
              onChange={(val) => {
                if (val) {
                  setLanguage(val);
                }
              }}
            />
          </Group>
          <Textarea
            label="Исходный код"
            placeholder="Вставьте код решения..."
            minRows={6}
            maxRows={14}
            autosize
            styles={{input: {fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace", fontSize: 12.5}}}
            value={code}
            onChange={(e) => setCode(e.currentTarget.value)}
          />
          <Group justify="flex-end">
            <Button
              leftSection={<IconPlus size={16} />}
              loading={submitting}
              onClick={() => {
                void handleCreate();
              }}
            >
              Добавить эталон
            </Button>
          </Group>
        </Stack>
      </Card>

      <Card withBorder radius="md" p="md">
        <Text fw={600} mb="sm">
          Загруженные эталоны ({references.length})
        </Text>
        {references.length === 0 ? (
          <Text size="sm" c="dimmed">
            Эталонных решений пока нет. Вы можете запускать проверку и без них (будут найдены пары
            и кластеры между участниками), либо добавить ИИ-решения выше.
          </Text>
        ) : (
          <Table striped highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Задача</Table.Th>
                <Table.Th>Метка</Table.Th>
                <Table.Th>Тип</Table.Th>
                <Table.Th>Язык</Table.Th>
                <Table.Th>Строк</Table.Th>
                <Table.Th style={{width: 50}} />
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {references.map((ref) => {
                const prob = problemById.get(ref.problem_id);
                const lineCount = ref.code.split(/\r?\n/).length;
                return (
                  <Table.Tr key={ref.id}>
                    <Table.Td>{prob ? `${prob.code}. ${prob.title}` : ref.problem_id}</Table.Td>
                    <Table.Td fw={600}>{ref.label}</Table.Td>
                    <Table.Td>
                      <Badge color={KIND_COLORS[ref.source_kind]} variant="light">
                        {KIND_LABELS[ref.source_kind]}
                      </Badge>
                    </Table.Td>
                    <Table.Td>{ref.language}</Table.Td>
                    <Table.Td>{lineCount}</Table.Td>
                    <Table.Td>
                      <ActionIcon
                        color="red"
                        variant="subtle"
                        aria-label="Удалить эталон"
                        onClick={() => {
                          void handleDelete(ref.id);
                        }}
                      >
                        <IconTrash size={16} />
                      </ActionIcon>
                    </Table.Td>
                  </Table.Tr>
                );
              })}
            </Table.Tbody>
          </Table>
        )}
      </Card>
    </Stack>
  );
};
