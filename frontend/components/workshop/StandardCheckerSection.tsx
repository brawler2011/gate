import {Button, Code, Group, ScrollArea, Select, Stack} from "@mantine/core";
import {useState, type ReactNode} from "react";

import {SaveActions} from "@/components/shared/SaveActions";
import {SectionPaper} from "@/components/workshop/SectionPaper";
import {useWorkshopDirty} from "@/components/workshop/WorkshopContext";
import {useLanguages, type SupportedLanguage} from "@/lib/languages";
import {useStandardCheckers} from "@/lib/systemLibrary";

import type {ProblemDraftChecker} from "@/contracts/core/v1/schema";

const cppLanguages = (catalog: SupportedLanguage[]): SupportedLanguage[] =>
  catalog.filter((language) => language.extensions.includes("cpp"));

const languageOptions = (catalog: SupportedLanguage[]) =>
  catalog.map((language) => ({value: language.id, label: language.name}));

type StandardCheckerSelectProps = {value: string | null; onChange: (name: string) => void};

const StandardCheckerSelect = ({value, onChange}: StandardCheckerSelectProps): ReactNode => {
  const checkers = useStandardCheckers() ?? [];
  return (
    <Select
      label="Стандартный чекер"
      placeholder="Выберите чекер"
      data={checkers.map((checker) => ({value: checker.name, label: `${checker.name} — ${checker.description}`}))}
      value={value}
      searchable
      allowDeselect={false}
      onChange={(name) => name && onChange(name)}
      w={460}
    />
  );
};

type NewStandardCheckerProps = {saving: boolean; onChoose: (name: string, language: string) => Promise<boolean>};

export const NewStandardChecker = ({saving, onChoose}: NewStandardCheckerProps): ReactNode => {
  const [name, setName] = useState<string | null>(null);
  const language = cppLanguages(useLanguages())[0]?.id;
  return (
    <>
      <StandardCheckerSelect value={name} onChange={setName} />
      <Button variant="light" disabled={!name || !language} loading={saving} onClick={() => name && language && void onChoose(name, language)}>
        Выбрать
      </Button>
    </>
  );
};

type StandardCheckerProps = {
  checker: ProblemDraftChecker;
  saving: boolean;
  onChange: (patch: Partial<ProblemDraftChecker>) => void;
  onCustomize: (source: string) => void;
  onDelete: () => void;
};

export const StandardChecker = ({
  checker,
  saving,
  onChange,
  onCustomize,
  onDelete,
}: StandardCheckerProps): ReactNode => {
  const catalog = useLanguages();
  const [selectedStandard, setSelectedStandard] = useState(checker.standard);
  const [selectedLanguage, setSelectedLanguage] = useState(checker.language);
  const dirty = selectedStandard !== checker.standard || selectedLanguage !== checker.language;
  useWorkshopDirty("standard-checker", dirty);

  const standard = useStandardCheckers()?.find((s) => s.name === selectedStandard);
  return (
    <SectionPaper
      title="Чекер"
      actions={
        <SaveActions
          dirty={dirty}
          saving={saving}
          onSave={() => onChange({standard: selectedStandard, language: selectedLanguage})}
          onReset={() => {
            setSelectedStandard(checker.standard);
            setSelectedLanguage(checker.language);
          }}
        />
      }
    >
      <Stack gap="md">
        <Group align="flex-end" wrap="wrap">
          <StandardCheckerSelect value={selectedStandard} onChange={setSelectedStandard} />
          <Select
            label="Язык"
            data={languageOptions(cppLanguages(catalog))}
            value={selectedLanguage}
            allowDeselect={false}
            onChange={(value) => value && setSelectedLanguage(value)}
            w={240}
          />
        </Group>
        <ScrollArea.Autosize mah={480}>
          <Code block>{standard?.content ?? ""}</Code>
        </ScrollArea.Autosize>
        <Group justify="space-between">
          <Button variant="subtle" color="red" loading={saving} onClick={onDelete}>
            Удалить
          </Button>
          <Button variant="default" disabled={!standard} loading={saving} onClick={() => standard && onCustomize(standard.content)}>
            Сделать редактируемую копию
          </Button>
        </Group>
      </Stack>
    </SectionPaper>
  );
};
