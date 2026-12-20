import type {AlgorithmTag} from "@/contracts/core/v1/schema";

export interface BankSelection {
  tags: string[];
  exclude_tags: string[];
  difficulty_min?: number;
  difficulty_max?: number;
  any_tag: boolean;
}

export const emptyBankSelection: BankSelection = {tags: [], exclude_tags: [], any_tag: false};

const names = (tag: AlgorithmTag) => [tag.id, tag.name, ...tag.aliases ?? []].map((s) => s.toLowerCase());

export const bankQuery = (text: string, filters: BankSelection, taxonomy: AlgorithmTag[]): {
  params: BankSelection & {search: string};
  error?: string;
} => {
  const params = {...filters, tags: [...filters.tags], exclude_tags: [...filters.exclude_tags], search: ""};
  const words: string[] = [];
  let error: string | undefined;
  let difficulty = filters.difficulty_min !== undefined || filters.difficulty_max !== undefined;
  for (const word of text.trim().split(/\s+/)) {
    const tag = /^(-?)tag:(.*)$/i.exec(word);
    if (tag) {
      const key = tag[2].toLowerCase();
      const id = taxonomy.find((t) => t.id === key)?.id ?? taxonomy.find((t) => names(t).includes(key))?.id;
      if (!id) {
        error = key ? `Неизвестный тег «${key}»` : "Укажите тег";
        break;
      }
      const list = tag[1] ? params.exclude_tags : params.tags;
      if (!list.includes(id)) {
        list.push(id);
      }
    } else if (/^difficulty:/i.test(word)) {
      const range = /^difficulty:(\d+)(?:\.\.(\d+))?$/i.exec(word);
      const min = Number(range?.[1]);
      const max = Number(range?.[2] ?? min);
      if (!range || min < 100 || max > 3500 || min > max || min % 100 || max % 100) {
        error = "Укажите рейтинг 100–3500 с шагом 100 или диапазон difficulty:1400..1800";
        break;
      }
      if (difficulty) {
        error = "Укажите сложность только один раз — в строке поиска или в фильтрах";
        break;
      }
      difficulty = true;
      params.difficulty_min = min;
      params.difficulty_max = max;
    } else {
      words.push(word);
    }
  }
  params.search = words.join(" ");
  if (params.tags.some((id) => params.exclude_tags.includes(id))) {
    error = "Один и тот же тег указан и исключён";
  }
  return {params, error};
};

export const bankSuggestions = (text: string, taxonomy: AlgorithmTag[]): {
  value: string; label: string; hint: string;
}[] => {
  const word = text.split(/\s+/).at(-1)?.toLowerCase() ?? "";
  if (!word) {
    return [];
  }
  const prefix = text.slice(0, -word.length);
  const tag = /^(-?tag:)(.*)$/.exec(word);
  if (tag) {
    return taxonomy.filter((t) => names(t).some((n) => n.includes(tag[2])))
      .map((t) => ({value: tag[1] + t.id, label: prefix + tag[1] + t.id + " ", hint: t.name}));
  }
  const rating = /^difficulty:(?:(\d+)\.\.)?(\d*)$/.exec(word);
  if (rating) {
    const start = rating[1] ? rating[1] + ".." : "";
    return Array.from({length: 35}, (_, i) => (i + 1) * 100)
      .filter((n) => n >= Number(rating[1] ?? 100) && String(n).startsWith(rating[2]))
      .map((n) => "difficulty:" + start + n)
      .map((key) => ({value: key, label: prefix + key + " ", hint: ""}));
  }
  return ["tag:", "-tag:", "difficulty:"]
    .filter((key) => key.startsWith(word) && key !== word)
    .map((key) => ({value: key, label: prefix + key, hint: ""}));
};
