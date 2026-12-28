import {ActionIcon, Alert, Anchor, Box, Button, FileInput, Grid, Group, Input, Loader, Select, SimpleGrid, Stack, Table, Text, TextInput, Tooltip} from "@mantine/core";
import {useClipboard, useDebouncedValue} from "@mantine/hooks";
import {IconCopy, IconDownload, IconPencil, IconTrash, IconUpload} from "@tabler/icons-react";
import {keepPreviousData, useMutation, useQuery} from "@tanstack/react-query";
import {useState} from "react";

import {ProblemSamples} from "@/components/problems/ProblemSamples";
import {StatementHtml} from "@/components/problems/StatementHtml";
import {CodeEditor} from "@/components/shared/CodeEditor";
import {SaveActions} from "@/components/shared/SaveActions";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {http, unwrap, type Problem} from "@/lib/api";
import {problemMessage} from "@/lib/problemText";

import {DraftGate} from "./draft/DraftGate";
import {emptyStatement, isInteractive, removeAsset, renameAsset, setStatement, STATEMENT_SECTIONS, type StatementSection} from "./draft/draftOps";
import {objectUrl, useSaveDraft, useUploadToDraft} from "./draft/useDraft";
import {useWorkshopDirty} from "./WorkshopContext";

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

const previewPath = (problemId: string, statement: ProblemDraftStatement) => ({
  params: {path: {id: problemId}},
  body: statement,
});

// Typing an unfinished command must not blank the preview, so the last good one stays until the next.
const Preview = ({draft, problemId, statement}: StatementProps): ReactNode => {
  const [debounced] = useDebouncedValue(statement, 600);
  const query = useQuery({
    queryKey: ["statement-preview", problemId, draft.revision, debounced],
    queryFn: ({signal}) =>
      unwrap(http.POST("/problems/{id}/draft/statement-preview", {...previewPath(problemId, debounced), signal})),
    placeholderData: keepPreviousData,
    retry: false,
  });
  const [shown, setShown] = useState(query.data);
  if (query.data && query.data !== shown) {
    setShown(query.data);
  }
  // Sections refer to assets by name, read as participants' statements read them.
  const assetUrl = (name: string): string | undefined => {
    const asset = draft.assets.find((a) => a.name === name);
    return asset && objectUrl(problemId, asset.object_id);
  };
  const section = (key: StatementSection): ReactNode => shown?.html[key] && (
    <Box key={key}>
      {key !== "legend" && (
        <Text fw={600} mb={4}>
          {SECTION_TITLES[key]}
        </Text>
      )}
      <StatementHtml html={shown.html[key]} assetUrl={assetUrl} />
    </Box>
  );
  return (
    <Stack gap="md" className="problem-statement">
      <Group gap="xs" h={22}>
        <Text size="sm" fw={500}>
          Предпросмотр
        </Text>
        {(query.isFetching || statement !== debounced) && <Loader size="xs" />}
      </Group>
      {query.error && <Alert color="red" style={{whiteSpace: "pre-wrap"}}>{previewError(query.error)}</Alert>}
      {statement.pdf ? (
        <>
          {assetUrl(statement.pdf) ? (
            <iframe
              src={assetUrl(statement.pdf)}
              title={statement.pdf}
              style={{width: "100%", height: "65vh", border: "1px solid var(--mantine-color-default-border)", borderRadius: "var(--mantine-radius-sm)"}}
            />
          ) : (
            <Alert color="red">PDF-файл «{statement.pdf}» не найден среди ассетов.</Alert>
          )}
          {section("tutorial")}
        </>
      ) : (
        shown && (
          <Stack gap="md" opacity={query.error ? 0.5 : 1}>
            <Text fw={700} size="xl">
              {statement.title.trim() || draft.title}
            </Text>
            {SITE_ORDER_BEFORE_SAMPLES.map(section)}
            <ProblemSamples samples={shown.samples} />
            {shown.pending_samples > 0 && (
              <Text size="sm" c="dimmed">
                Примеров, которые появятся после сборки: {shown.pending_samples}
              </Text>
            )}
            {SITE_ORDER_AFTER_SAMPLES.map(section)}
          </Stack>
        )
      )}
    </Stack>
  );
};

const PdfButton = ({problemId, statement}: {problemId: string; statement: ProblemDraftStatement}): ReactNode => {
  const pdf = useMutation({
    mutationFn: () => unwrap(http.POST("/problems/{id}/draft/statement-preview.pdf", {...previewPath(problemId, statement), parseAs: "blob"})),
    onSuccess: (blob) => {
      const link = Object.assign(document.createElement("a"), {href: URL.createObjectURL(blob), download: `statement-${statement.language}.pdf`});
      link.click();
      URL.revokeObjectURL(link.href);
    },
  });
  return (
    <Stack gap="xs">
      <Button
        variant="default"
        fullWidth
        leftSection={<IconDownload size={16} />}
        loading={pdf.isPending}
        onClick={() => pdf.mutate()}
      >
        Скачать PDF
      </Button>
      {pdf.error && <Alert color="red" style={{whiteSpace: "pre-wrap"}}>{previewError(pdf.error)}</Alert>}
    </Stack>
  );
};

type LanguageProps = {
  draft: ProblemDraft;
  problemId: string;
  language: string;
  onLanguage: (language: string) => void;
};

const LanguagePicker = ({draft, problemId, language, onLanguage}: LanguageProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const languages = draft.statements.map((s) => s.language);
  const {data: available = []} = useQuery({
    queryKey: ["statement-languages"],
    queryFn: async () => (await unwrap(http.GET("/statement-languages"))).languages,
    staleTime: Infinity,
  });
  const addable = available
    .filter((code) => !languages.includes(code))
    .map((code) => ({value: code, label: code.toUpperCase()}));
  const options = [...new Set([...languages, language])].map((value) => ({value, label: value.toUpperCase()}));

  const addLanguage = async (code: string | null) => {
    if (code && (await save((current) => setStatement(current, emptyStatement(code))))) {
      onLanguage(code);
    }
  };

  return (
    <Stack gap="xs">
      <Select label="Язык" data={options} value={language} allowDeselect={false} onChange={(value) => value && onLanguage(value)} />
      <Select
        placeholder="Добавить язык…"
        data={addable}
        value={null}
        onChange={(code) => void addLanguage(code)}
        disabled={isSaving || addable.length === 0}
        searchable
      />
    </Stack>
  );
};

const StatementWorkspace = ({draft, problemId, language, onLanguage}: LanguageProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const stored = draft.statements.find((s) => s.language === language) ?? emptyStatement(language);
  const [statement, setLocal] = useState(stored);
  const changed =
    statement.title !== stored.title
    || (statement.pdf ?? "") !== (stored.pdf ?? "")
    || STATEMENT_SECTIONS.some((key) => statement[key] !== stored[key]);
  useWorkshopDirty(`statement:${language}`, changed);

  const handleSave = () => {
    if (changed && !isSaving) {
      void save((current) => setStatement(current, statement));
    }
  };
  const pdfAssets = draft.assets.filter((a) => a.name.toLowerCase().endsWith(".pdf")).map((a) => a.name);
  const sections = statement.pdf
    ? (["tutorial"] as StatementSection[])
    : STATEMENT_SECTIONS.filter(
      (key) =>
        (key !== "interaction" || isInteractive(draft.type) || stored.interaction !== "") &&
          (key !== "scoring" || draft.grading === "points" || stored.scoring !== ""),
    );
  return (
    <Grid gutter="lg">
      <Grid.Col span={{base: 12, md: 3}}>
        <Stack gap="lg">
          <SectionPaper title="Условие">
            <LanguagePicker draft={draft} problemId={problemId} language={language} onLanguage={onLanguage} />
            <PdfButton problemId={problemId} statement={statement} />
          </SectionPaper>
          <AssetsSection draft={draft} problemId={problemId} />
        </Stack>
      </Grid.Col>
      <Grid.Col span={{base: 12, md: 9}}>
        <SectionPaper
          title="Текст условия"
          actions={
            <SaveActions
              dirty={changed}
              saving={isSaving}
              onSave={handleSave}
              onReset={() => setLocal(stored)}
            />
          }
        >
          <SimpleGrid cols={{base: 1, lg: 2}} spacing="lg">
            <Stack gap="sm">
              <TextInput
                label={`Название (${language.toUpperCase()})`}
                placeholder={draft.title}
                value={statement.title}
                onChange={(e) => setLocal({...statement, title: e.currentTarget.value})}
              />
              {(pdfAssets.length > 0 || statement.pdf) && (
                <Select
                  label="PDF-условие (вместо LaTeX-секций)"
                  placeholder="Использовать LaTeX-секции"
                  clearable
                  data={[...new Set([...pdfAssets, ...(statement.pdf ? [statement.pdf] : [])])]}
                  value={statement.pdf || null}
                  onChange={(value) =>
                    setLocal(
                      value
                        ? {...statement, legend: "", input: "", output: "", notes: "", interaction: "", scoring: "", pdf: value}
                        : {...statement, pdf: undefined},
                    )
                  }
                />
              )}
              {sections.map((key) => (
                <Stack key={key} gap={4}>
                  <Input.Label labelElement="div">{SECTION_TITLES[key]}</Input.Label>
                  <CodeEditor
                    accessibleLabel={SECTION_TITLES[key]}
                    language="latex"
                    lineWrapping
                    minHeight={key === "legend" ? 176 : 76}
                    maxHeight={620}
                    value={statement[key]}
                    onChange={(value) => setLocal({...statement, [key]: value})}
                    onSave={handleSave}
                  />
                </Stack>
              ))}
            </Stack>
            <Preview draft={draft} problemId={problemId} statement={statement} />
          </SimpleGrid>
        </SectionPaper>
      </Grid.Col>
    </Grid>
  );
};

const StatementTab = ({draft, problemId}: {draft: ProblemDraft; problemId: string}): ReactNode => {
  const [language, setLanguage] = useState<string>(draft.statements[0]?.language ?? "ru");
  return (
    <StatementWorkspace
      key={language}
      draft={draft}
      problemId={problemId}
      language={language}
      onLanguage={setLanguage}
    />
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
    <SectionPaper title="Ресурсы">
      <Stack gap="sm">
        <FileInput value={file} onChange={setFile} placeholder="Изображение, PDF…" />
        {file && (
          <TextInput
            label="Имя ресурса"
            placeholder={file.name}
            value={assetName}
            onChange={(e) => setAssetName(e.currentTarget.value)}
          />
        )}
        <Button
          variant="light"
          fullWidth
          leftSection={<IconUpload size={16} />}
          disabled={!file}
          loading={isUploading}
          onClick={() => void handleUpload()}
        >
          Загрузить
        </Button>
        {draft.assets.length === 0 ? (
          <Text size="sm" c="dimmed">
            Ресурсов нет.
          </Text>
        ) : (
          <Table>
            <Table.Tbody>
              {draft.assets.map((asset) => (
                <Table.Tr key={asset.name}>
                  <Table.Td px={0} style={{wordBreak: "break-all"}}>
                    <Anchor href={objectUrl(problemId, asset.object_id)} target="_blank" rel="noreferrer" size="sm">
                      {asset.name}
                    </Anchor>
                  </Table.Td>
                  <Table.Td px={0} w={1}>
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
  <DraftGate problemId={problemId}>{(draft) => <StatementTab draft={draft} problemId={problemId} />}</DraftGate>
);
