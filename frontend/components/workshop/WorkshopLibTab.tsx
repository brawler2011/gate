import {
  ActionIcon,
  Anchor,
  Badge,
  Button,
  Code,
  Divider,
  Grid,
  Group,
  Menu,
  Modal,
  NavLink,
  Popover,
  ScrollArea,
  Stack,
  Text,
  TextInput,
  Tooltip,
} from "@mantine/core";
import {IconFile, IconFolder, IconPlus} from "@tabler/icons-react";
import {useState, type ReactNode} from "react";
import {useSearchParams} from "react-router-dom";

import {SectionPaper} from "@/components/workshop/SectionPaper";
import {useSystemLibrary} from "@/lib/systemLibrary";

import {DraftGate} from "./draft/DraftGate";
import {
  addDraftFile,
  addLibraryFile,
  addSystemFile,
  filesOf,
  LIBRARY,
  removeDraftFile,
  removeLibraryFile,
  renameLibraryFile,
  startAutoUpdate,
  stopAutoUpdate,
  updateDraftFile,
  updateLibraryFile,
} from "./draft/draftOps";
import {SourceEditor} from "./draft/SourceEditor";
import {objectUrl, useSaveDraft} from "./draft/useDraft";

import type {FileList, FilesOwner} from "./draft/draftOps";
import type {ProblemDraft, ProblemDraftLibraryFile} from "@/contracts/core/v1/schema";

type RenameProps = {name: string; saving: boolean; onRename: (name: string) => void};

const RenameFile = ({name, saving, onRename}: RenameProps): ReactNode => {
  const [value, setValue] = useState(name);
  return (
    <Group gap="xs" align="flex-end" wrap="nowrap">
      <TextInput style={{flex: 1}} label="Имя файла" value={value} onChange={(e) => setValue(e.currentTarget.value)} />
      <Button variant="default" disabled={value.trim() === "" || value.trim() === name} loading={saving} onClick={() => onRename(value.trim())}>
        Переименовать
      </Button>
    </Group>
  );
};

const libraryNote = (file: ProblemDraftLibraryFile): string | undefined => {
  if (file.auto_update) {
    return "авто";
  }
  return file.object_id ? "bin" : undefined;
};

const SolutionName = ({draft, problemId}: {draft: ProblemDraft; problemId: string}): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const [value, setValue] = useState(draft.solution_name);
  return (
    <Group gap="xs" align="flex-end" wrap="nowrap">
      <TextInput
        size="xs"
        style={{flex: 1}}
        label="Имя модуля решения"
        placeholder="aplusb"
        value={value}
        onChange={(e) => setValue(e.currentTarget.value)}
      />
      <Button
        size="xs"
        variant="default"
        disabled={value.trim() === draft.solution_name}
        loading={isSaving}
        onClick={() => void save((current) => ({...current, solution_name: value.trim()}))}
      >
        Сохранить имя
      </Button>
    </Group>
  );
};

type SystemFileProps = {
  name: string;
  saving: boolean;
  onStop: (text: string) => void;
  onDelete: () => void;
};

const SystemFile = ({name, saving, onStop, onDelete}: SystemFileProps): ReactNode => {
  const system = useSystemLibrary()?.find((s) => s.name === name);
  return (
    <Stack gap="sm">
      <Group justify="space-between" wrap="wrap" gap="xs">
        <Group gap="xs">
          <Text ff="monospace" size="sm" fw={600}>
            {name}
          </Text>
          <Badge size="xs" variant="light">
            {system?.version ? `v${system.version} · ` : ""}автообновление
          </Badge>
        </Group>
        <Group gap="xs">
          <Button size="xs" variant="subtle" color="red" loading={saving} onClick={onDelete}>
            Удалить
          </Button>
          <Button size="xs" variant="default" disabled={!system} loading={saving} onClick={() => system && onStop(system.content)}>
            Отключить автообновление
          </Button>
        </Group>
      </Group>
      <ScrollArea.Autosize mah={520}>
        <Code block>{system?.content ?? ""}</Code>
      </ScrollArea.Autosize>
    </Stack>
  );
};

type StartProps = {name: string; version: string; saving: boolean; onStart: () => void};

const StartAutoUpdate = ({name, version, saving, onStart}: StartProps): ReactNode => {
  const [confirming, setConfirming] = useState(false);
  return (
    <>
      <Button size="xs" variant="default" loading={saving} onClick={() => setConfirming(true)}>
        Включить автообновление
      </Button>
      <Modal opened={confirming} onClose={() => setConfirming(false)} title="Включить автообновление?" centered>
        <Stack>
          <Text size="sm">
            Текст {name} заменится системным {version}.
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setConfirming(false)}>
              Отмена
            </Button>
            <Button
              onClick={() => {
                setConfirming(false);
                onStart();
              }}
            >
              Заменить
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  );
};

type AddFilePopoverProps = {
  placeholder: string;
  saving: boolean;
  onCreate: (name: string) => Promise<boolean>;
  systemFiles?: Array<{name: string; version: string}>;
  onAddSystem?: (name: string) => Promise<void>;
};

const AddFilePopover = ({placeholder, saving, onCreate, systemFiles, onAddSystem}: AddFilePopoverProps): ReactNode => {
  const [opened, setOpened] = useState(false);
  const [name, setName] = useState("");

  const submit = async () => {
    const trimmed = name.trim();
    if (!trimmed) {
      return;
    }
    if (await onCreate(trimmed)) {
      setName("");
      setOpened(false);
    }
  };

  return (
    <Popover opened={opened} onChange={setOpened} position="bottom-end" width={260} shadow="sm" withinPortal>
      <Popover.Target>
        <Tooltip label="Добавить файл">
          <ActionIcon size="xs" variant="subtle" color="gray" onClick={() => setOpened((o) => !o)}>
            <IconPlus size={14} />
          </ActionIcon>
        </Tooltip>
      </Popover.Target>
      <Popover.Dropdown>
        <Stack gap="xs">
          <Group gap="xs" wrap="nowrap">
            <TextInput
              size="xs"
              style={{flex: 1}}
              placeholder={placeholder}
              value={name}
              onChange={(e) => setName(e.currentTarget.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  void submit();
                }
              }}
            />
            <Button size="xs" disabled={name.trim() === ""} loading={saving} onClick={() => void submit()}>
              Создать
            </Button>
          </Group>
          {systemFiles && systemFiles.length > 0 && onAddSystem && (
            <>
              <Divider label="Системные" labelPosition="left" />
              <Stack gap={2}>
                {systemFiles.map((s) => (
                  <Button
                    key={s.name}
                    size="xs"
                    variant="subtle"
                    color="gray"
                    justify="space-between"
                    ff="monospace"
                    onClick={() => {
                      setOpened(false);
                      void onAddSystem(s.name);
                    }}
                  >
                    {s.name} {s.version}
                  </Button>
                ))}
              </Stack>
            </>
          )}
        </Stack>
      </Popover.Dropdown>
    </Popover>
  );
};

type FileMapProps = {
  draft: ProblemDraft;
  problemId: string;
  owner: FilesOwner;
  title: string;
  empty: string;
  param: string;
};

// FileMapPanel edits a program's own files inside WorkshopComponentsTab.
export const FileMapPanel = ({draft, problemId, owner, title, empty, param}: FileMapProps): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const [params, setParams] = useSearchParams();
  const [newName, setNewName] = useState("");
  const files = filesOf(draft, owner);
  const names = Object.keys(files).sort();
  const name = names.find((n) => n === params.get(param)) ?? names[0];
  const selected = name === undefined ? undefined : {name, ...files[name]};

  const open = (target: string) => {
    const next = new URLSearchParams(params);
    next.set(param, target);
    setParams(next, {replace: true});
  };

  const handleCreate = async () => {
    const trimmed = newName.trim();
    if (await save((current) => (trimmed in filesOf(current, owner) ? {error: `Файл «${trimmed}» уже есть`} : addLibraryFile(current, trimmed, owner)))) {
      setNewName("");
      open(trimmed);
    }
  };

  const handleRename = async (from: string, to: string) => {
    if (await save((current) => renameLibraryFile(current, from, to, owner))) {
      open(to);
    }
  };

  const system = useSystemLibrary() ?? [];
  const missing = system.filter((s) => !(s.name in files));
  const systemCopy = system.find((s) => s.name === selected?.name);

  const handleAddSystem = async (sysName: string) => {
    if (await save((current) => addSystemFile(current, sysName, owner))) {
      open(sysName);
    }
  };

  const systemMenu = missing.length > 0 && (
    <Menu position="bottom-end">
      <Menu.Target>
        <Button size="xs" variant="default" loading={isSaving}>
          Системный файл
        </Button>
      </Menu.Target>
      <Menu.Dropdown>
        {missing.map((s) => (
          <Menu.Item key={s.name} onClick={() => void handleAddSystem(s.name)}>
            {s.name} {s.version}
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  );

  return (
    <SectionPaper title={title} actions={systemMenu}>
      <Stack gap="md">
        <Group gap="xs" align="flex-end" wrap="wrap">
          {names.map((item) => (
            <Button
              key={item}
              size="xs"
              variant={item === selected?.name ? "filled" : "light"}
              color={item === selected?.name ? "blue" : "gray"}
              ff="monospace"
              onClick={() => open(item)}
            >
              {item}
            </Button>
          ))}
          <Group gap="xs" align="flex-end" wrap="nowrap" ml={names.length > 0 ? "auto" : 0}>
            <TextInput
              size="xs"
              placeholder="helper.h"
              value={newName}
              onChange={(e) => setNewName(e.currentTarget.value)}
              w={180}
            />
            <Button size="xs" variant="light" disabled={newName.trim() === ""} loading={isSaving} onClick={() => void handleCreate()}>
              Создать
            </Button>
          </Group>
        </Group>
        {names.length === 0 ? (
          <Text size="sm" c="dimmed">
            {empty}
          </Text>
        ) : (
          <>
            {selected?.auto_update && (
              <SystemFile
                key={selected.name}
                name={selected.name}
                saving={isSaving}
                onStop={(text) => void save((current) => stopAutoUpdate(current, selected.name, text, owner))}
                onDelete={() => void save((current) => removeLibraryFile(current, selected.name, owner))}
              />
            )}
            {selected?.object_id && (
              <Stack gap="md">
                <RenameFile key={`rename:${selected.name}`} name={selected.name} saving={isSaving} onRename={(nextName) => void handleRename(selected.name, nextName)} />
                <Group justify="space-between">
                  <Text size="xs" c="dimmed">
                    Двоичный файл
                  </Text>
                  <Group gap="xs">
                    <Button size="xs" variant="subtle" color="red" loading={isSaving} onClick={() => void save((current) => removeLibraryFile(current, selected.name, owner))}>
                      Удалить
                    </Button>
                    <Anchor href={objectUrl(problemId, selected.object_id)} target="_blank" rel="noreferrer" size="sm">
                      Скачать
                    </Anchor>
                  </Group>
                </Group>
              </Stack>
            )}
            {selected && !selected.auto_update && !selected.object_id && (
              <Stack gap="md">
                <Group justify="space-between" align="flex-end" wrap="wrap" gap="xs">
                  <div style={{flex: 1, minWidth: 220}}>
                    <RenameFile
                      key={`rename:${selected.name}`}
                      name={selected.name}
                      saving={isSaving}
                      onRename={(nextName) => void handleRename(selected.name, nextName)}
                    />
                  </div>
                  {systemCopy && (
                    <StartAutoUpdate
                      name={selected.name}
                      version={systemCopy.version}
                      saving={isSaving}
                      onStart={() => void save((current) => startAutoUpdate(current, selected.name, owner))}
                    />
                  )}
                </Group>
                <SourceEditor
                  key={`source:${selected.name}`}
                  label={selected.name}
                  content={selected.content}
                  saving={isSaving}
                  onSave={(content) =>
                    void save((current) => updateLibraryFile(current, selected.name, {content}, owner))
                  }
                  onDelete={() => void save((current) => removeLibraryFile(current, selected.name, owner))}
                />
              </Stack>
            )}
          </>
        )}
      </Stack>
    </SectionPaper>
  );
};

type SelectedEntry =
  | {kind: "library"; name: string}
  | {kind: FileList; name: string};

const parseSelection = (raw: string | null): SelectedEntry | null => {
  if (!raw) {
    return null;
  }
  const idx = raw.indexOf(":");
  if (idx === -1) {
    return {kind: "library", name: raw};
  }
  const kind = raw.slice(0, idx);
  const name = raw.slice(idx + 1);
  if (kind === "library" || kind === "graders" || kind === "attachments") {
    return {kind, name};
  }
  return null;
};

const LibWorkspace = ({draft, problemId}: {draft: ProblemDraft; problemId: string}): ReactNode => {
  const {save, isSaving} = useSaveDraft(problemId);
  const [params, setParams] = useSearchParams();
  const libNames = Object.keys(draft.library).sort();
  const system = useSystemLibrary() ?? [];
  const missingSystem = system.filter((s) => !(s.name in draft.library));

  const open = (entry: SelectedEntry) => {
    const next = new URLSearchParams(params);
    next.set("file", `${entry.kind}:${entry.name}`);
    setParams(next, {replace: true});
  };

  const resolveSelected = (): SelectedEntry | null => {
    const parsed = parseSelection(params.get("file"));
    if (parsed) {
      if (parsed.kind === "library" && parsed.name in draft.library) {
        return parsed;
      }
      if (parsed.kind !== "library" && draft[parsed.kind].some((f) => f.name === parsed.name)) {
        return parsed;
      }
    }
    if (libNames.length > 0) {
      return {kind: "library", name: libNames[0]!};
    }
    if (draft.graders.length > 0) {
      return {kind: "graders", name: draft.graders[0]!.name};
    }
    if (draft.attachments.length > 0) {
      return {kind: "attachments", name: draft.attachments[0]!.name};
    }
    return null;
  };

  const selected = resolveSelected();
  const isSelected = (kind: SelectedEntry["kind"], name: string) =>
    selected?.kind === kind && selected.name === name;

  const createLib = async (name: string) => {
    const ok = await save((current) =>
      name in current.library ? {error: `Файл «${name}» уже есть`} : addLibraryFile(current, name, LIBRARY),
    );
    if (ok) {
      open({kind: "library", name});
    }
    return ok;
  };

  const createListFile = async (list: FileList, name: string) => {
    const ok = await save((current) => addDraftFile(current, list, name));
    if (ok) {
      open({kind: list, name});
    }
    return ok;
  };

  const addSys = async (name: string) => {
    if (await save((current) => addSystemFile(current, name, LIBRARY))) {
      open({kind: "library", name});
    }
  };

  const renderEditor = (): ReactNode => {
    if (!selected) {
      return (
        <Text size="sm" c="dimmed">
          Файлов нет. Нажмите «+» рядом с нужной папкой слева.
        </Text>
      );
    }
    if (selected.kind === "library") {
      const file = draft.library[selected.name];
      if (!file) {
        return null;
      }
      const systemCopy = system.find((s) => s.name === selected.name);
      if (file.auto_update) {
        return (
          <SystemFile
            key={selected.name}
            name={selected.name}
            saving={isSaving}
            onStop={(text) => void save((current) => stopAutoUpdate(current, selected.name, text, LIBRARY))}
            onDelete={() => void save((current) => removeLibraryFile(current, selected.name, LIBRARY))}
          />
        );
      }
      if (file.object_id) {
        return (
          <Stack gap="md">
            <RenameFile
              key={`rename:lib:${selected.name}`}
              name={selected.name}
              saving={isSaving}
              onRename={async (nextName) => {
                if (await save((current) => renameLibraryFile(current, selected.name, nextName, LIBRARY))) {
                  open({kind: "library", name: nextName});
                }
              }}
            />
            <Group justify="space-between">
              <Text size="xs" c="dimmed">
                Двоичный файл
              </Text>
              <Group gap="xs">
                <Button size="xs" variant="subtle" color="red" loading={isSaving} onClick={() => void save((current) => removeLibraryFile(current, selected.name, LIBRARY))}>
                  Удалить
                </Button>
                <Anchor href={objectUrl(problemId, file.object_id)} target="_blank" rel="noreferrer" size="sm">
                  Скачать
                </Anchor>
              </Group>
            </Group>
          </Stack>
        );
      }
      return (
        <Stack gap="md">
          <Group justify="space-between" align="flex-end" wrap="wrap" gap="xs">
            <div style={{flex: 1, minWidth: 220}}>
              <RenameFile
                key={`rename:lib:${selected.name}`}
                name={selected.name}
                saving={isSaving}
                onRename={async (nextName) => {
                  if (await save((current) => renameLibraryFile(current, selected.name, nextName, LIBRARY))) {
                    open({kind: "library", name: nextName});
                  }
                }}
              />
            </div>
            {systemCopy && (
              <StartAutoUpdate
                name={selected.name}
                version={systemCopy.version}
                saving={isSaving}
                onStart={() => void save((current) => startAutoUpdate(current, selected.name, LIBRARY))}
              />
            )}
          </Group>
          <SourceEditor
            key={`source:lib:${selected.name}`}
            label={selected.name}
            content={file.content}
            saving={isSaving}
            onSave={(content) =>
              void save((current) => updateLibraryFile(current, selected.name, {content}, LIBRARY))
            }
            onDelete={() => void save((current) => removeLibraryFile(current, selected.name, LIBRARY))}
          />
        </Stack>
      );
    }

    const list = selected.kind;
    const file = draft[list].find((f) => f.name === selected.name);
    if (!file) {
      return null;
    }
    return (
      <Stack gap="md">
        <RenameFile
          key={`rename:${list}:${file.name}`}
          name={file.name}
          saving={isSaving}
          onRename={async (nextName) => {
            if (await save((current) => updateDraftFile(current, list, file.name, {name: nextName}))) {
              open({kind: list, name: nextName});
            }
          }}
        />
        <SourceEditor
          key={`source:${list}:${file.name}`}
          label={file.name}
          content={file.content}
          saving={isSaving}
          onSave={(content) => void save((current) => updateDraftFile(current, list, file.name, {content}))}
          onDelete={() => void save((current) => removeDraftFile(current, list, file.name))}
        />
      </Stack>
    );
  };

  return (
    <Grid gutter="md">
      <Grid.Col span={{base: 12, md: 3}}>
        <SectionPaper title="Файлы">
          <Stack gap="sm">
            {/* Библиотека */}
            <Stack gap={2}>
              <Group justify="space-between" px={4}>
                <Group gap={6}>
                  <IconFolder size={14} color="var(--gate-text-muted)" />
                  <Text size="xs" fw={600} c="dimmed">
                    Библиотека ({libNames.length})
                  </Text>
                </Group>
                <AddFilePopover
                  placeholder="helper.h"
                  saving={isSaving}
                  onCreate={createLib}
                  systemFiles={missingSystem}
                  onAddSystem={addSys}
                />
              </Group>
              {libNames.map((item) => (
                <NavLink
                  key={item}
                  active={isSelected("library", item)}
                  label={item}
                  leftSection={<IconFile size={13} />}
                  rightSection={
                    libraryNote(draft.library[item]!) && (
                      <Badge size="xs" variant="light" color="gray">
                        {libraryNote(draft.library[item]!)}
                      </Badge>
                    )
                  }
                  onClick={() => open({kind: "library", name: item})}
                  ff="monospace"
                />
              ))}
            </Stack>

            {/* Грейдеры (недоступны для output-only) */}
            {(draft.type !== "output-only" || draft.graders.length > 0) && (
              <>
                <Divider />
                <Stack gap={4}>
                  <Group justify="space-between" px={4}>
                    <Group gap={6}>
                      <IconFolder size={14} color="var(--gate-text-muted)" />
                      <Text size="xs" fw={600} c="dimmed">
                        Грейдеры ({draft.graders.length})
                      </Text>
                    </Group>
                    <AddFilePopover
                      placeholder="grader.cpp"
                      saving={isSaving}
                      onCreate={(name) => createListFile("graders", name)}
                    />
                  </Group>
                  {draft.graders.map((file) => (
                    <NavLink
                      key={file.name}
                      active={isSelected("graders", file.name)}
                      label={file.name}
                      leftSection={<IconFile size={13} />}
                      onClick={() => open({kind: "graders", name: file.name})}
                      ff="monospace"
                    />
                  ))}
                  {(draft.graders.length > 0 || draft.solution_name !== "") && (
                    <SolutionName key={draft.solution_name} draft={draft} problemId={problemId} />
                  )}
                </Stack>
              </>
            )}

            <Divider />

            {/* Файлы участников */}
            <Stack gap={2}>
              <Group justify="space-between" px={4}>
                <Group gap={6}>
                  <IconFolder size={14} color="var(--gate-text-muted)" />
                  <Text size="xs" fw={600} c="dimmed">
                    Файлы участников ({draft.attachments.length})
                  </Text>
                </Group>
                <AddFilePopover
                  placeholder="header.h"
                  saving={isSaving}
                  onCreate={(name) => createListFile("attachments", name)}
                />
              </Group>
              {draft.attachments.map((file) => (
                <NavLink
                  key={file.name}
                  active={isSelected("attachments", file.name)}
                  label={file.name}
                  leftSection={<IconFile size={13} />}
                  onClick={() => open({kind: "attachments", name: file.name})}
                  ff="monospace"
                />
              ))}
            </Stack>
          </Stack>
        </SectionPaper>
      </Grid.Col>

      <Grid.Col span={{base: 12, md: 9}}>
        <SectionPaper>{renderEditor()}</SectionPaper>
      </Grid.Col>
    </Grid>
  );
};

type Props = {
  problemId: string;
};

export const WorkshopLibTab = ({problemId}: Props): ReactNode => (
  <DraftGate problemId={problemId}>{(draft) => <LibWorkspace draft={draft} problemId={problemId} />}</DraftGate>
);
