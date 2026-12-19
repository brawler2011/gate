import {ActionIcon, Badge, Button, Grid, Group, MultiSelect, NavLink, Popover, Select, Stack, Text, TextInput, Tooltip} from "@mantine/core";
import {IconPlus} from "@tabler/icons-react";
import {useState} from "react";
import {useSearchParams} from "react-router-dom";

import {SaveActions} from "@/components/shared/SaveActions";
import {CheckerTests, ValidatorTests} from "@/components/workshop/ProgramTests";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {ResultBadge, SolutionExpectation, useLastSolutionResults} from "@/components/workshop/SolutionExpectation";
import {NewStandardChecker, StandardChecker} from "@/components/workshop/StandardCheckerSection";
import {useWorkshopDirty} from "@/components/workshop/WorkshopContext";
import {FileMapPanel} from "@/components/workshop/WorkshopLibTab";
import {languageName, useLanguages, type SupportedLanguage} from "@/lib/languages";
import {useSystemLibrary} from "@/lib/systemLibrary";

import {DraftGate} from "./draft/DraftGate";
import {
  addProgram,
  customChecker,
  customizeChecker,
  groupLabel,
  groupRows,
  isSingleRole,
  programsOf,
  removeProgram,
  renameProgram,
  ROLE_LABELS,
  setSingleProgram,
  setValidatorGroups,
  standardChecker,
  updateProgram,
  type ComponentRole,
  type ListRole,
  type SingleRole,
} from "./draft/draftOps";
import {SourceEditor} from "./draft/SourceEditor";
import {componentTemplate} from "./draft/templates";
import {useSaveDraft} from "./draft/useDraft";

import type {ProblemBuildSolution, ProblemDraft, ProblemDraftChecker} from "@/contracts/core/v1/schema";
import type {ReactNode} from "react";

type DraftProgram = Pick<ProblemDraftChecker, "language" | "source" | "files">;

const languageOptions = (catalog: SupportedLanguage[]) =>
  catalog.map((language) => ({value: language.id, label: language.name}));

const template = (catalog: SupportedLanguage[], role: ComponentRole, id: string): string =>
  componentTemplate(role, catalog.find((language) => language.id === id));

type ProgramEditorProps = {
  label: string;
  program: DraftProgram;
  saving: boolean;
  onChange: (patch: Partial<DraftProgram>) => void;
  onDelete: () => void;
  children?: ReactNode;
};

const ProgramEditor = (props: ProgramEditorProps): ReactNode => {
  const {label, program, saving, onChange, onDelete, children} = props;
  const catalog = useLanguages();
  const [language, setLanguage] = useState(program.language);
  const langDirty = language !== program.language;
  useWorkshopDirty(`program-lang:${label}`, langDirty);

  return (
    <SectionPaper>
      <Stack gap="md">
        <Group align="flex-end" wrap="wrap">
          <Select
            label="Язык"
            data={languageOptions(catalog)}
            value={language}
            allowDeselect={false}
            onChange={(value) => value && setLanguage(value)}
            w={240}
          />
          {langDirty && (
            <SaveActions
              dirty={langDirty}
              saving={saving}
              onSave={() => onChange({language})}
              onReset={() => setLanguage(program.language)}
            />
          )}
          {children}
        </Group>
        <SourceEditor
          label={label}
          content={program.source}
          language={language}
          saving={saving}
          onSave={(source) => onChange({source, language})}
          onDelete={onDelete}
        />
      </Stack>
    </SectionPaper>
  );
};

const ValidatorGroupsControl = ({
  draft,
  name,
  saving,
  onSave,
}: {
  draft: ProblemDraft;
  name: string;
  saving: boolean;
  onSave: (groups: string[]) => void;
}): ReactNode => {
  const stored = draft.validators.find((v) => v.name === name)?.groups ?? [];
  const [groups, setGroups] = useState<string[]>(stored);
  const dirty = groups.length !== stored.length || groups.some((g, i) => g !== stored[i]);
  useWorkshopDirty(`validator-groups:${name}`, dirty);

  return (
    <Group align="flex-end" gap="xs" wrap="nowrap">
      <MultiSelect
        label="Группы"
        placeholder="Все тесты"
        data={groupRows(draft)
          .filter(({depth}) => depth > 0)
          .map(({group}) => ({value: group.id, label: groupLabel(group)}))}
        value={groups}
        onChange={setGroups}
        clearable
        w={280}
      />
      {dirty && (
        <SaveActions
          dirty={dirty}
          saving={saving}
          onSave={() => onSave(groups)}
          onReset={() => setGroups(stored)}
        />
      )}
    </Group>
  );
};

// Imported programs of another format, such as ICPC validators, run behind a system adapter that speaks testlib to Gate.
const AdapterNote = ({adapter}: {adapter?: string}): ReactNode =>
  adapter ? <Text size="xs" c="dimmed">Запускается через системный переходник {adapter}</Text> : null;

const ownFilesNote = (): string => "Файлов нет.";

const NewProgramForm = ({withName, saving, onCreate}: {
  withName: boolean;
  saving: boolean;
  onCreate: (name: string, language: string) => Promise<boolean>;
}): ReactNode => {
  const [name, setName] = useState("");
  const catalog = useLanguages();
  const [chosen, setLanguage] = useState<string | null>(null);
  const language = chosen ?? catalog[0]?.id ?? null;
  return (
    <>
      {withName && (
        <TextInput label="Новая программа" placeholder="main" value={name} onChange={(e) => setName(e.currentTarget.value)} />
      )}
      <Select
        label="Язык"
        data={languageOptions(catalog)}
        value={language}
        allowDeselect={false}
        onChange={setLanguage}
        comboboxProps={{withinPortal: false}}
      />
      <Button
        variant="light"
        disabled={(withName && name.trim() === "") || !language}
        loading={saving}
        onClick={() => language && void onCreate(name.trim(), language).then((ok) => ok && setName(""))}
      >
        Создать
      </Button>
    </>
  );
};

type PanelProps<Role> = {draft: ProblemDraft; problemId: string; role: Role};

const SinglePanel = ({draft, problemId, role}: PanelProps<SingleRole>): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const catalog = useLanguages();
  const systemFiles = useSystemLibrary()?.map((file) => file.name) ?? [];
  const program = draft[role];
  if (!program) {
    return (
      <SectionPaper title={ROLE_LABELS[role]}>
        <Stack gap="xs" maw={role === "checker" ? 520 : 320}>
          <Text size="sm" c="dimmed">
            {ROLE_LABELS[role]} ещё не создан.
          </Text>
          {role === "checker" && (
            <NewStandardChecker
              saving={isSaving}
              onChoose={(name, language) => save((current) => setSingleProgram(current, "checker", standardChecker(name, language)))}
            />
          )}
          <NewProgramForm
            withName={false}
            saving={isSaving}
            onCreate={(_, language) => {
              const source = template(catalog, role, language);
              return save((current) =>
                role === "checker"
                  ? setSingleProgram(current, "checker", customChecker(language, source))
                  : setSingleProgram(current, "interactor", {language, source, files: {}, adapter: "", args: []}),
              );
            }}
          />
        </Stack>
      </SectionPaper>
    );
  }
  const checker = role === "checker" ? draft.checker : null;
  if (checker?.standard) {
    return (
      <Stack gap="lg">
        <StandardChecker
          checker={checker}
          saving={isSaving}
          onChange={(patch) => void save((current) => setSingleProgram(current, "checker", {...(current.checker ?? checker), ...patch}))}
          onCustomize={(source) => void save((current) => customizeChecker(current, source, systemFiles))}
          onDelete={() => void save((current) => setSingleProgram(current, "checker", null))}
        />
        <CheckerTests draft={draft} problemId={problemId} />
      </Stack>
    );
  }
  return (
    <Stack gap="lg">
      <ProgramEditor
        label={ROLE_LABELS[role]}
        program={program}
        saving={isSaving}
        onChange={(patch) =>
          void save((current) => setSingleProgram(current, role, {...(current[role] ?? program), ...patch}))
        }
        onDelete={() => void save((current) => setSingleProgram(current, role, null))}
      >
        <AdapterNote adapter={draft[role]?.adapter} />
      </ProgramEditor>
      <FileMapPanel draft={draft} problemId={problemId} owner={{role}} title="Файлы программы" empty={ownFilesNote()} param="program-file" />
      {checker && <CheckerTests draft={draft} problemId={problemId} />}
    </Stack>
  );
};

const RenameControl = ({name, saving, onRename}: {
  name: string;
  saving: boolean;
  onRename: (name: string) => void;
}): ReactNode => {
  const [value, setValue] = useState(name);
  return (
    <>
      <TextInput label="Название" value={value} onChange={(e) => setValue(e.currentTarget.value)} w={200} />
      <Button
        variant="default"
        disabled={value.trim() === "" || value.trim() === name}
        loading={saving}
        onClick={() => onRename(value.trim())}
      >
        Переименовать
      </Button>
    </>
  );
};

const ListPanel = ({draft, problemId, role}: PanelProps<ListRole>): ReactNode => {
  const catalog = useLanguages();
  const {save, isSaving} = useSaveDraft(problemId);
  const [params, setParams] = useSearchParams();
  const programs = programsOf(draft, role);
  const results = useLastSolutionResults(problemId, role === "solution");
  const resultOf = (name: string) => results?.find((r) => r.name === name);
  // Keep editor identity across renames to preserve unsaved source.
  const [renamed, setRenamed] = useState<Record<string, string>>({});
  const editorKey = (name: string): string => renamed[name] ?? `name:${name}`;
  // While a rename is saved, the URL may still hold the old name.
  const component = params.get("component");
  const selected =
    programs.find((p) => p.name === component) ??
    programs.find((p) => component !== null && editorKey(p.name) === editorKey(component)) ??
    programs[0];

  const open = (name: string) => {
    const next = new URLSearchParams(params);
    next.set("component", name);
    setParams(next, {replace: true});
  };

  const create = async (newName: string, language: string): Promise<boolean> => {
    const ok = await save((current) => addProgram(current, role, newName, language, template(catalog, role, language)));
    if (ok) {
      // Never the identity of a program renamed away from this name.
      setRenamed((current) => ({...current, [newName]: crypto.randomUUID()}));
      open(newName);
    }
    return ok;
  };

  const rename = async (from: string, to: string): Promise<void> => {
    // The saved draft renders before save resolves, so the identity moves first.
    const previous = renamed;
    const identity = editorKey(from);
    setRenamed({...renamed, [to]: identity});
    if (await save((current) => renameProgram(current, role, from, to))) {
      // `from` keeps resolving to the renamed program until the URL follows.
      open(to);
    } else {
      setRenamed(previous);
    }
  };

  const [addOpened, setAddOpened] = useState(false);

  const addAction = (
    <Popover opened={addOpened} onChange={setAddOpened} position="bottom-end" width={280} shadow="sm" withinPortal>
      <Popover.Target>
        <Tooltip label="Создать">
          <ActionIcon size="sm" variant="subtle" color="gray" onClick={() => setAddOpened((o) => !o)}>
            <IconPlus size={15} />
          </ActionIcon>
        </Tooltip>
      </Popover.Target>
      <Popover.Dropdown>
        <Stack gap="xs">
          <NewProgramForm
            withName
            saving={isSaving}
            onCreate={async (name, language) => {
              const ok = await create(name, language);
              if (ok) {
                setAddOpened(false);
              }
              return ok;
            }}
          />
        </Stack>
      </Popover.Dropdown>
    </Popover>
  );

  return (
    <Grid gutter="md">
      <Grid.Col span={{base: 12, md: 3}}>
        <SectionPaper title={ROLE_LABELS[role]} actions={addAction}>
          <Stack gap={4}>
            {programs.length === 0 && (
              <Stack gap="xs">
                <Text size="sm" c="dimmed">
                  Программ пока нет.
                </Text>
                <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => setAddOpened(true)}>
                  Создать
                </Button>
              </Stack>
            )}
            {programs.map((program) => (
              <NavLink
                key={program.name}
                active={program.name === selected?.name}
                label={program.name}
                description={languageName(catalog, program.language)}
                rightSection={
                  role === "solution" ? (
                    <Group gap={4} wrap="nowrap">
                      {draft.main_solution === program.name && (
                        <Badge size="xs" variant="light">
                          Главное
                        </Badge>
                      )}
                      {resultOf(program.name) && (
                        <ResultBadge result={resultOf(program.name) as ProblemBuildSolution} />
                      )}
                    </Group>
                  ) : undefined
                }
                onClick={() => open(program.name)}
              />
            ))}
          </Stack>
        </SectionPaper>
      </Grid.Col>
      <Grid.Col span={{base: 12, md: 9}}>
        {selected ? (
          <Stack gap="lg">
            <ProgramEditor
              key={editorKey(selected.name)}
              label={selected.name}
              program={selected}
              saving={isSaving}
              onChange={(patch) => void save((current) => updateProgram(current, role, selected.name, patch))}
              onDelete={() => void save((current) => removeProgram(current, role, selected.name))}
            >
              <RenameControl
                name={selected.name}
                saving={isSaving}
                onRename={(name) => void rename(selected.name, name)}
              />
              {role === "validator" && <AdapterNote adapter={draft.validators.find((v) => v.name === selected.name)?.adapter} />}
              {role === "validator" && (
                <ValidatorGroupsControl
                  key={`${selected.name}:${draft.revision}`}
                  draft={draft}
                  name={selected.name}
                  saving={isSaving}
                  onSave={(groups) => void save((current) => setValidatorGroups(current, selected.name, groups))}
                />
              )}
              {role === "solution" && (
                <SolutionExpectation
                  key={`${selected.name}:${draft.revision}`}
                  draft={draft}
                  name={selected.name}
                  saving={isSaving}
                  result={resultOf(selected.name)}
                  onChange={(change) => void save(change)}
                />
              )}
              {role === "solution" && draft.main_solution !== selected.name && (
                <Button
                  variant="light"
                  loading={isSaving}
                  onClick={() => void save((current) => ({...current, main_solution: selected.name}))}
                >
                  Сделать главным
                </Button>
              )}
            </ProgramEditor>
            <FileMapPanel
              key={`files:${editorKey(selected.name)}`}
              draft={draft}
              problemId={problemId}
              owner={{role, name: selected.name}}
              title="Файлы программы"
              empty={ownFilesNote()}
              param="program-file"
            />
            {role === "validator" && (
              <ValidatorTests key={editorKey(selected.name)} draft={draft} problemId={problemId} name={selected.name} />
            )}
          </Stack>
        ) : (
          <SectionPaper>
            <Text size="sm" c="dimmed">
              Создайте программу, чтобы начать.
            </Text>
          </SectionPaper>
        )}
      </Grid.Col>
    </Grid>
  );
};

type Props = {
  problemId: string;
  role: ComponentRole;
};

export const WorkshopComponentsTab = ({problemId, role}: Props): ReactNode => (
  <Stack gap="lg">
    <DraftGate problemId={problemId}>
      {(draft) =>
        isSingleRole(role) ? (
          <SinglePanel draft={draft} problemId={problemId} role={role} />
        ) : (
          <ListPanel draft={draft} problemId={problemId} role={role} />
        )
      }
    </DraftGate>
  </Stack>
);
