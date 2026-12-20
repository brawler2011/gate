import type {AlgorithmTag} from "@/contracts/core/v1/schema";

export interface BankSelection {
  tags: string[];
  exclude_tags: string[];
  difficulty_min?: number;
  difficulty_max?: number;
  any_tag: boolean;
  semantic?: boolean;
}

export const emptyBankSelection: BankSelection = {tags: [], exclude_tags: [], any_tag: false};

export const rating = {min: 100, max: 3500, step: 100};
export const validRating = (n: number): boolean => n >= rating.min && n <= rating.max && n % rating.step === 0;
export const ratingHint = `${rating.min}–${rating.max} с шагом ${rating.step}`;

export const bankParams = (params: Record<string, string>): BankSelection & {search: string; ready_only: boolean} => ({
  search: params.search ?? "",
  ready_only: params.ready_only === "true",
  tags: params.tags?.split(",") ?? [],
  exclude_tags: params.exclude_tags?.split(",") ?? [],
  any_tag: params.any_tag === "true",
  semantic: params.semantic === "true",
  difficulty_min: Number(params.difficulty_min) || undefined,
  difficulty_max: Number(params.difficulty_max) || undefined,
});

const names = (tag: AlgorithmTag) =>
  [tag.id, tag.id.replaceAll("-", " "), tag.name, ...tag.aliases ?? []].map((s) => s.toLowerCase());

export const bankQuery = (text: string, filters: BankSelection, taxonomy: AlgorithmTag[]): {
  params: BankSelection & {search: string};
  error?: string;
} => {
  const params = {...filters, tags: [...filters.tags], exclude_tags: [...filters.exclude_tags], search: ""};
  const words: string[] = [];
  let error: string | undefined;
  let difficulty = filters.difficulty_min !== undefined || filters.difficulty_max !== undefined;
  for (const word of text.match(/-?tag:"[^"]*"|\S+/gi) ?? []) {
    const tag = /^(-?)tag:(.*)$/i.exec(word);
    if (tag) {
      const key = tag[2].replace(/^"(.*)"$/, "$1").toLowerCase();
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
      if (!range || !validRating(min) || !validRating(max) || min > max) {
        error = `Укажите рейтинг ${ratingHint} или диапазон difficulty:1400..1800`;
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
  const {difficulty_min: min, difficulty_max: max} = params;
  if ((min !== undefined && !validRating(min)) || (max !== undefined && !validRating(max))) {
    error = `Укажите рейтинг ${ratingHint}`;
  } else if (min !== undefined && max !== undefined && min > max) {
    error = "Минимальная сложность выше максимальной";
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
  const range = /^difficulty:(?:(\d+)\.\.)?(\d*)$/.exec(word);
  if (range) {
    const start = range[1] ? range[1] + ".." : "";
    return Array.from({length: (rating.max - rating.min) / rating.step + 1}, (_, i) => rating.min + i * rating.step)
      .filter((n) => n >= Number(range[1] ?? rating.min) && String(n).startsWith(range[2]))
      .map((n) => "difficulty:" + start + n)
      .map((key) => ({value: key, label: prefix + key + " ", hint: ""}));
  }
  return ["tag:", "-tag:", "difficulty:"]
    .filter((key) => key.startsWith(word) && key !== word)
    .map((key) => ({value: key, label: prefix + key, hint: ""}));
};
