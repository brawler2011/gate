import {Checkbox, Group, MultiSelect, NumberInput} from "@mantine/core";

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
}

export const BankFilters = ({value, onChange}: Props): ReactNode => {
  const options = useTagOptions();
  return (
    <Group gap="xs" align="end">
      <MultiSelect label="Алгоритмы" searchable clearable {...options} value={value.tags}
        onChange={(tags) => onChange({...value, tags})} style={{flex: 1, minWidth: 180}} />
      <MultiSelect label="Исключить" searchable clearable {...options} value={value.exclude_tags}
        onChange={(tags) => onChange({...value, exclude_tags: tags})} style={{flex: 1, minWidth: 180}} />
      <NumberInput label="Сложность от" w={116} {...rating} value={value.difficulty_min ?? ""}
        onChange={(n) => onChange({...value, difficulty_min: typeof n === "number" ? n : undefined})} />
      <NumberInput label="До" w={100} {...rating} value={value.difficulty_max ?? ""}
        onChange={(n) => onChange({...value, difficulty_max: typeof n === "number" ? n : undefined})} />
      <Checkbox mb={8} label="Любой тег" checked={value.any_tag}
        onChange={(e) => onChange({...value, any_tag: e.currentTarget.checked})} />
      <Checkbox mb={8} label="Искать похожие по смыслу" checked={Boolean(value.semantic)}
        onChange={(e) => onChange({...value, semantic: e.currentTarget.checked})} />
    </Group>
  );
};
