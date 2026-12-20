import {Checkbox, Group, MultiSelect, NumberInput} from "@mantine/core";

import {api} from "@/lib/api";
import {bankQuery, bankSuggestions, type BankSelection} from "@/lib/bankSearch";

import type {ReactNode} from "react";

const useTaxonomy = () => {
  const {data} = api.useQuery("get", "/problems", {params: {query: {include_taxonomy: true, pageSize: 1}}}, {staleTime: Infinity});
  return data?.taxonomy ?? [];
};

export const useTagOptions = (): {value: string; label: string}[] =>
  useTaxonomy().map((t) => ({value: t.id, label: t.name + " · " + t.id}));

type Option = {value: string; label?: string};

export const useBankSearch = (text: string, filters: BankSelection): ReturnType<typeof bankQuery> & {
  suggestions: ReturnType<typeof bankSuggestions>;
  renderOption: (input: {option: Option}) => string;
} => {
  const taxonomy = useTaxonomy();
  const suggestions = bankSuggestions(text, taxonomy);
  const renderOption = ({option}: {option: Option}) => {
    const item = suggestions.find((s) => s.value === option.value);
    if (!item) {
      return option.label ?? option.value;
    }
    return item.hint ? item.value + " · " + item.hint : item.value;
  };
  return {...bankQuery(text, filters, taxonomy), suggestions, renderOption};
};

interface Props {
  value: BankSelection;
  onChange: (value: BankSelection) => void;
}

export const BankFilters = ({value, onChange}: Props): ReactNode => {
  const options = useTagOptions();
  return (
    <Group gap="xs" align="end">
      <MultiSelect label="Алгоритмы" searchable clearable data={options} value={value.tags}
        onChange={(tags) => onChange({...value, tags})} style={{flex: 1, minWidth: 180}} />
      <MultiSelect label="Исключить" searchable clearable data={options} value={value.exclude_tags}
        onChange={(tags) => onChange({...value, exclude_tags: tags})} style={{flex: 1, minWidth: 180}} />
      <NumberInput label="Сложность от" w={116} min={100} max={3500} step={100} value={value.difficulty_min ?? ""}
        onChange={(n) => onChange({...value, difficulty_min: typeof n === "number" ? n : undefined})} />
      <NumberInput label="До" w={100} min={100} max={3500} step={100} value={value.difficulty_max ?? ""}
        onChange={(n) => onChange({...value, difficulty_max: typeof n === "number" ? n : undefined})} />
      <Checkbox mb={8} label="Любой тег" checked={value.any_tag}
        onChange={(e) => onChange({...value, any_tag: e.currentTarget.checked})} />
    </Group>
  );
};
