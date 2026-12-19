import {Checkbox, Group, MultiSelect, NumberInput} from "@mantine/core";

import {api} from "@/lib/api";

import type {ReactNode} from "react";

export const useTagOptions = (): {value: string; label: string}[] => {
  const {data} = api.useQuery("get", "/problems", {params: {query: {include_taxonomy: true, pageSize: 1}}}, {staleTime: Infinity});
  return data?.taxonomy?.map((t) => ({value: t.id, label: t.name + " · " + t.id})) ?? [];
};

export interface BankSelection {
  tags: string[];
  exclude_tags: string[];
  difficulty_min?: number;
  difficulty_max?: number;
  any_tag: boolean;
}

export const emptyBankSelection: BankSelection = {tags: [], exclude_tags: [], any_tag: false};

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
