"use client";

import {ActionIcon, Alert, Anchor, Box, Button, FileInput, Group, Select, SimpleGrid, Stack, Table, Text, TextInput, Textarea, Tooltip} from "@mantine/core";
import {useClipboard} from "@mantine/hooks";
import {IconCopy, IconPencil, IconTrash, IconUpload} from "@tabler/icons-react";
import {useMutation, useQuery} from "@tanstack/react-query";
import {useState} from "react";

import {ProblemSamples} from "@/components/problems/ProblemSamples";
import {StatementHtml} from "@/components/problems/StatementHtml";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {api, unwrap, type Problem} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {DraftGate} from "./draft/DraftGate";
import {emptyStatement, isInteractive, removeAsset, renameAsset, setStatement, STATEMENT_SECTIONS, type StatementSection} from "./draft/draftOps";
import {objectUrl, useSaveDraft, useUploadToDraft} from "./draft/useDraft";

import "../problems/Problem.css";

import type {ProblemDraft, ProblemDraftStatement} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

const SECTION_TITLES: Record<StatementSection, string> = {
  legend: "Условие",
  input: "Формат входных данных",
  output: "Формат выходных данных",
  interaction: "Протокол взаимодействия",
  notes: "Примечания",
  scoring: "Система оценки",
  tutorial: "Разбор",
};

// The contest page's order, where samples go between scoring and notes.
const SITE_ORDER_BEFORE_SAMPLES: StatementSection[] = ["legend", "input", "output", "interaction", "scoring"];
const SITE_ORDER_AFTER_SAMPLES: StatementSection[] = ["notes", "tutorial"];

type StatementProps = {draft: ProblemDraft; problemId: string; statement: ProblemDraftStatement};

// Typesetting diagnostics name the section, line and command; their English text says more than the code.
const previewError = (error: unknown): string => {
  const problem = error as Partial<Problem>;
  return problem.code === "format" && problem.detail ? problem.detail : problemMessage(error, "Не удалось построить предпросмотр");
};

const Preview = ({draft, problemId, statement}: StatementProps): ReactNode => {
  const path = {params: {path: {id: problemId}}, body: statement};
  const html = useMutation({mutationFn: () => unwrap(api.POST("/problems/{id}/draft/statement-preview", path))});
  const pdf = useMutation({
    mutationFn: () => unwrap(api.POST("/problems/{id}/draft/statement-preview.pdf", {...path, parseAs: "blob"})),
    onSuccess: (blob) => {
      const link = Object.assign(document.createElement("a"), {href: URL.createObjectURL(blob), download: `statement-${statement.language}.pdf`});
      link.click();
      URL.revokeObjectURL(link.href);
    },
  });
  // Sections refer to assets by name, read as participants' statements read them.
  const assetUrl = (name: string): string | undefined => {
    const asset = draft.assets.find((a) => a.name === name);
    return asset && objectUrl(problemId, asset.object_id);
  };
  const error = html.error ?? pdf.error;
  const section = (key: StatementSection): ReactNode => html.data?.html[key] && (
    <Box key={key}>
      {key !== "legend" && (
        <Text fw={600} mb={4}>
          {SECTION_TITLES[key]}
        </Text>
      )}
      <StatementHtml html={html.data.html[key]} assetUrl={assetUrl} />
    </Box>
  );
  return (
    <Stack gap="md" className="problem-statement">
      <Group gap="xs">
        <Button size="xs" variant="light" loading={html.isPending} onClick={() => html.mutate()}>
          Обновить предпросмотр
        </Button>
        <Button size="xs" variant="default" loading={pdf.isPending} onClick={() => pdf.mutate()}>
          Скачать PDF
        </Button>
      </Group>
      {error && <Alert color="red" style={{whiteSpace: "pre-wrap"}}>{previewError(error)}</Alert>}
      {html.data && (
        <>
          <Text fw={700} size="xl">
            {statement.title.trim() || draft.title}
          </Text>
          {SITE_ORDER_BEFORE_SAMPLES.map(section)}
          <ProblemSamples samples={html.data.samples} />
          {html.data.pending_samples > 0 && (
            <Text size="sm" c="dimmed">
              Примеров, которые появятся после сборки: {html.data.pending_samples}
            </Text>
          )}
          {SITE_ORDER_AFTER_SAMPLES.map(section)}
        </>
      )}
    </Stack>
  );
};

const StatementForm = ({draft, problemId, statement: stored}: StatementProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const [statement, setLocal] = useState(stored);
  const changed = statement.title !== stored.title || STATEMENT_SECTIONS.some((key) => statement[key] !== stored[key]);
  const sections = STATEMENT_SECTIONS.filter((key) => key !== "interaction" || isInteractive(draft.type) || stored.interaction !== "");
  return (
    <Stack gap="md">
      <SimpleGrid cols={{base: 1, md: 2}} spacing="md">
        <Stack gap="sm">
          <TextInput
            label="Название"
            placeholder={draft.title}
            value={statement.title}
            onChange={(e) => setLocal({...statement, title: e.currentTarget.value})}
          />
          {sections.map((key) => (
            <Textarea
              key={key}
              label={SECTION_TITLES[key]}
              value={statement[key]}
              onChange={(e) => setLocal({...statement, [key]: e.currentTarget.value})}
              autosize
              minRows={key === "legend" ? 8 : 3}
              maxRows={30}
              styles={{input: {fontFamily: "var(--mantine-font-family-monospace)"}}}
            />
          ))}
        </Stack>
        <Box>
          <Text size="sm" fw={500} mb={4}>
            Предпросмотр
          </Text>
          <Preview draft={draft} problemId={problemId} statement={statement} />
        </Box>
      </SimpleGrid>
      <Group justify="flex-end">
        <Button
          disabled={!changed}
          loading={isSaving}
          onClick={() => void save((current) => setStatement(current, statement))}
        >
          Сохранить условие
        </Button>
      </Group>
    </Stack>
  );
};

const StatementEditor = ({draft, problemId}: {draft: ProblemDraft; problemId: string}): ReactNode => {
  const {save} = useSaveDraft(problemId);
  const languages = draft.statements.map((s) => s.language);
  const [language, setLanguage] = useState<string>(languages[0] ?? "ru");
  const [newLanguage, setNewLanguage] = useState<string | null>(null);
  const {data: available = []} = useQuery({
    queryKey: ["statement-languages"],
    queryFn: async () => (await unwrap(api.GET("/statement-languages"))).languages,
    staleTime: Infinity,
  });
  const stored = draft.statements.find((s) => s.language === language) ?? emptyStatement(language);
  const addable = available
    .filter((code) => !languages.includes(code))
    .map((code) => ({value: code, label: code.toUpperCase()}));

  const addLanguage = async (code: string) => {
    if (!languages.includes(code) && !(await save((current) => setStatement(current, emptyStatement(code))))) {
      return;
    }
    setNewLanguage(null);
    setLanguage(code);
  };

  const options = [...new Set([...languages, language])].map((value) => ({value, label: value.toUpperCase()}));

  return (
    <SectionPaper title="Условие">
      <Stack gap="md">
        <Group align="flex-end" wrap="wrap">
          <Select label="Язык" data={options} value={language} allowDeselect={false} onChange={(value) => value && setLanguage(value)} w={120} />
          <Select
            label="Новый язык"
            data={addable}
            value={newLanguage}
            onChange={setNewLanguage}
            searchable
            w={120}
          />
          <Button variant="light" disabled={newLanguage === null} onClick={() => newLanguage && void addLanguage(newLanguage)}>
            Добавить
          </Button>
        </Group>
        <Text size="xs" c="dimmed">
          Разделы пишутся на LaTeX, как в Polygon; пустое название — название задачи. Изображения подключаются по имени ресурса: <code>{"\\includegraphics{pic.png}"}</code>. Разбор не печатается; участникам его показывают по настройкам контеста.
        </Text>
        <StatementForm key={language} draft={draft} problemId={problemId} statement={stored} />
      </Stack>
    </SectionPaper>
  );
};

const AssetsSection = ({draft, problemId}: {draft: ProblemDraft; problemId: string}): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const {upload, isUploading} = useUploadToDraft(problemId);
  const clipboard = useClipboard();
  const [file, setFile] = useState<File | null>(null);
  const [assetName, setAssetName] = useState("");

  const handleUpload = async () => {
    if (!file) {
      return;
    }
    try {
      await upload({change: {asset_name: assetName.trim() || file.name}, files: {asset: file}});
      setFile(null);
      setAssetName("");
    } catch {
      // The mutation already reported the failure.
    }
  };

  const rename = (name: string) => {
    const next = window.prompt("Новое имя ресурса", name)?.trim();
    if (next && next !== name) {
      void save((current) => renameAsset(current, name, next));
    }
  };

  return (
    <SectionPaper title="Ресурсы условия">
      <Stack gap="sm">
        <Group align="flex-end" wrap="wrap">
          <FileInput label="Файл" value={file} onChange={setFile} placeholder="Изображение, PDF…" style={{minWidth: 240}} />
          <TextInput
            label="Имя ресурса"
            placeholder={file?.name ?? "pic.png"}
            value={assetName}
            onChange={(e) => setAssetName(e.currentTarget.value)}
            style={{minWidth: 240}}
          />
          <Button
            leftSection={<IconUpload size={16} />}
            disabled={!file}
            loading={isUploading}
            onClick={() => void handleUpload()}
          >
            Загрузить
          </Button>
        </Group>
        {draft.assets.length === 0 ? (
          <Text size="sm" c="dimmed">
            Ресурсов нет.
          </Text>
        ) : (
          <Table withTableBorder>
            <Table.Tbody>
              {draft.assets.map((asset) => (
                <Table.Tr key={asset.name}>
                  <Table.Td>
                    <Anchor href={objectUrl(problemId, asset.object_id)} target="_blank" rel="noreferrer" size="sm">
                      {asset.name}
                    </Anchor>
                  </Table.Td>
                  <Table.Td w={120}>
                    <Group gap={4} wrap="nowrap">
                      <Tooltip label="Копировать команду LaTeX">
                        <ActionIcon variant="subtle" aria-label={`Копировать ссылку на ${asset.name}`} onClick={() => clipboard.copy(`\\includegraphics{${asset.name}}`)}>
                          <IconCopy size={16} />
                        </ActionIcon>
                      </Tooltip>
                      <Tooltip label="Переименовать">
                        <ActionIcon variant="subtle" aria-label={`Переименовать ${asset.name}`} disabled={isSaving} onClick={() => rename(asset.name)}>
                          <IconPencil size={16} />
                        </ActionIcon>
                      </Tooltip>
                      <Tooltip label="Удалить">
                        <ActionIcon
                          variant="subtle"
                          color="red"
                          aria-label={`Удалить ${asset.name}`}
                          disabled={isSaving}
                          onClick={() => void save((current) => removeAsset(current, asset.name))}
                        >
                          <IconTrash size={16} />
                        </ActionIcon>
                      </Tooltip>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        )}
      </Stack>
    </SectionPaper>
  );
};

type Props = {
  problemId: string;
};

export const WorkshopStatementTab = ({problemId}: Props): ReactNode => (
  <Box p="lg">
    <Stack gap="lg" maw={1200} mx="auto">
      <DraftGate problemId={problemId}>
        {(draft) => (
          <>
            <StatementEditor draft={draft} problemId={problemId} />
            <AssetsSection draft={draft} problemId={problemId} />
          </>
        )}
      </DraftGate>
    </Stack>
  </Box>
);
