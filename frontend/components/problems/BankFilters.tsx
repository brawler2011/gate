import {Checkbox, Group, MultiSelect, NumberInput, Pill, Stack} from "@mantine/core";

import {api} from "@/lib/api";
import {bankQuery, bankSuggestions, rating, type BankSelection} from "@/lib/bankSearch";

import type {ReactNode} from "react";

const useTaxonomy = () => api.useQuery("get", "/problems/tags", {}, {staleTime: Infinity});

export const useTagOptions = (): {
  data: {value: string; label: string}[];
  disabled: boolean;
  placeholder?: string;
  error?: string;
} => {
  const {data, isPending, isError} = useTaxonomy();
  return {
    data: (data ?? []).map((t) => ({value: t.id, label: t.name + " · " + t.id})),
    disabled: !data,
    placeholder: isPending ? "Загрузка тегов…" : undefined,
    error: isError ? "Не удалось загрузить теги" : undefined,
  };
};

export const searchMode = (semantic: boolean, requested?: boolean): string => {
  if (semantic) {
    return "Похожие задачи по смыслу";
  }
  return requested ? "Модель недоступна. Показаны совпадения по тексту и тегам." : "Поиск по тексту и тегам без модели";
};

type Option = {value: string; label?: string};

export const useBankSearch = (text: string, filters: BankSelection): ReturnType<typeof bankQuery> & {
  suggestions: ReturnType<typeof bankSuggestions>;
  renderOption: (input: {option: Option}) => string;
} => {
  const {data: taxonomy = [], isPending, isError} = useTaxonomy();
  const suggestions = bankSuggestions(text, taxonomy);
  const renderOption = ({option}: {option: Option}) => {
    const item = suggestions.find((s) => s.value === option.value);
    if (!item) {
      return option.label ?? option.value;
    }
    return item.hint ? item.value + " · " + item.hint : item.value;
  };
  const query = bankQuery(text, filters, taxonomy);
  if ((isPending || isError) && /(?:^|\s)-?tag:/i.test(text)) {
    query.error = isPending ? "Загрузка тегов…" : "Не удалось загрузить теги";
  }
  return {...query, suggestions, renderOption};
};

interface Props {
  value: BankSelection;
  onChange: (value: BankSelection) => void;
  comboboxWithinPortal?: boolean;
}

export const countActiveBankFilters = (value: BankSelection): number =>
  value.tags.length +
  value.exclude_tags.length +
  Number(value.difficulty_min !== undefined || value.difficulty_max !== undefined) +
  Number(value.any_tag) +
  Number(Boolean(value.semantic));

const formatDifficultyRange = (min?: number, max?: number): string => {
  if (min !== undefined && max !== undefined) {
    return min === max ? `Сложность: ${min}` : `Сложность: ${min}–${max}`;
  }
  if (min !== undefined) {
    return `Сложность: от ${min}`;
  }
  return `Сложность: до ${max}`;
};

export const BankFilterChips = ({value, onChange}: Pick<Props, "value" | "onChange">): ReactNode => {
  const {data: taxonomy = []} = useTaxonomy();
  const tagName = (id: string) => taxonomy.find((t) => t.id === id)?.name ?? id;

  const chips: Array<{key: string; label: string; onRemove: () => void}> = [
    ...value.tags.map((id) => ({
      key: `tag:${id}`,
      label: tagName(id),
      onRemove: () => onChange({...value, tags: value.tags.filter((t) => t !== id)}),
    })),
    ...value.exclude_tags.map((id) => ({
      key: `exclude:${id}`,
      label: `Без: ${tagName(id)}`,
      onRemove: () => onChange({...value, exclude_tags: value.exclude_tags.filter((t) => t !== id)}),
    })),
  ];

  if (value.difficulty_min !== undefined || value.difficulty_max !== undefined) {
    chips.push({
      key: "difficulty",
      label: formatDifficultyRange(value.difficulty_min, value.difficulty_max),
      onRemove: () => onChange({...value, difficulty_min: undefined, difficulty_max: undefined}),
    });
  }
  if (value.any_tag) {
    chips.push({
      key: "any_tag",
      label: "Любой тег",
      onRemove: () => onChange({...value, any_tag: false}),
    });
  }
  if (value.semantic) {
    chips.push({
      key: "semantic",
      label: "По смыслу",
      onRemove: () => onChange({...value, semantic: false}),
    });
  }

  if (chips.length === 0) {
    return null;
  }

  return (
    <Pill.Group gap="xs">
      {chips.map((chip) => (
        <Pill
          key={chip.key}
          size="sm"
          withRemoveButton
          onRemove={chip.onRemove}
          removeButtonProps={{
            "aria-label": `Убрать фильтр «${chip.label}»`,
            "aria-hidden": false,
            tabIndex: 0,
          }}
        >
          {chip.label}
        </Pill>
      ))}
    </Pill.Group>
  );
};

export const BankFilters = ({value, onChange, comboboxWithinPortal = true}: Props): ReactNode => {
  const options = useTagOptions();
  const comboboxProps = comboboxWithinPortal ? undefined : {withinPortal: false};
  return (
    <Stack gap="xs">
      <MultiSelect
        label="Алгоритмы"
        searchable
        clearable
        comboboxProps={comboboxProps}
        {...options}
        placeholder={options.placeholder ?? "Выберите теги"}
        value={value.tags}
        onChange={(tags) => onChange({...value, tags})}
      />
      <MultiSelect
        label="Исключить"
        searchable
        clearable
        comboboxProps={comboboxProps}
        {...options}
        placeholder={options.placeholder ?? "Выберите теги"}
        value={value.exclude_tags}
        onChange={(tags) => onChange({...value, exclude_tags: tags})}
      />
      <Group grow gap="xs" align="start">
        <NumberInput
          label="Сложность от"
          {...rating}
          value={value.difficulty_min ?? ""}
          onChange={(n) => onChange({...value, difficulty_min: typeof n === "number" ? n : undefined})}
        />
        <NumberInput
          label="До"
          {...rating}
          value={value.difficulty_max ?? ""}
          onChange={(n) => onChange({...value, difficulty_max: typeof n === "number" ? n : undefined})}
        />
      </Group>
      <Checkbox
        label="Любой тег"
        checked={value.any_tag}
        onChange={(e) => onChange({...value, any_tag: e.currentTarget.checked})}
      />
      <Checkbox
        label="Искать похожие по смыслу"
        checked={Boolean(value.semantic)}
        onChange={(e) => onChange({...value, semantic: e.currentTarget.checked})}
      />
    </Stack>
  );
};
