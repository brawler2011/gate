export const numberToLetters = (num?: number | null): string => {
  if (!num || num <= 0) {
    return "?";
  }
  
  let result = "";
  let n = num;
  
  while (n > 0) {
    n--;
    result = String.fromCharCode(65 + (n % 26)) + result;
    n = Math.floor(n / 26);
  }
  
  return result;
};

export const lettersToNumber = (str?: string | null): number => {
  if (!str) {
    return 0;
  }
  
  const trimmed = str.trim();
  if (!/^[A-Z]+$/.test(trimmed)) {
    return 0;
  }
  
  let result = 0;
  for (let i = 0; i < trimmed.length; i++) {
    result = result * 26 + (trimmed.charCodeAt(i) - 64);
  }
  
  return result;
};

export const SubmissionState = {
  TESTING: 1,
  COMPILATION_ERROR: 101,
  TIME_LIMIT: 102,
  MEMORY_LIMIT: 103,
  RUNTIME_ERROR: 104,
  PRESENTATION_ERROR: 105,
  WRONG_ANSWER: 106,
  INTERNAL_ERROR: 107,
  PARTIAL: 108,
  OUTPUT_LIMIT: 109,
  IDLENESS_LIMIT: 110,
  ACCEPTED: 200,
  DISQUALIFIED: 300,
} as const;

type VerdictMeta = {
  color: string;
  label: string;
  short: string;
  withTestNumber?: boolean;
};

const VERDICT_META: Record<number, VerdictMeta> = {
  [SubmissionState.TESTING]: {color: "blue", label: "Тестируется", short: "Тестируется"},
  [SubmissionState.COMPILATION_ERROR]: {color: "orange", label: "Ошибка компиляции", short: "CE"},
  [SubmissionState.TIME_LIMIT]: {color: "red", label: "Превышено время исполнения", short: "TLE", withTestNumber: true},
  [SubmissionState.MEMORY_LIMIT]: {color: "red", label: "Превышено ограничение памяти", short: "MLE", withTestNumber: true},
  [SubmissionState.RUNTIME_ERROR]: {color: "red", label: "Ошибка исполнения", short: "RE", withTestNumber: true},
  [SubmissionState.PRESENTATION_ERROR]: {color: "red", label: "Ошибка форматирования", short: "PE", withTestNumber: true},
  [SubmissionState.WRONG_ANSWER]: {color: "red", label: "Неправильный ответ", short: "WA", withTestNumber: true},
  [SubmissionState.INTERNAL_ERROR]: {color: "purple", label: "Ошибка тестирующей системы", short: "IE"},
  [SubmissionState.PARTIAL]: {color: "yellow", label: "Частичное решение", short: "PT"},
  [SubmissionState.OUTPUT_LIMIT]: {color: "red", label: "Превышен лимит вывода", short: "OLE", withTestNumber: true},
  [SubmissionState.IDLENESS_LIMIT]: {color: "red", label: "Превышено время ожидания", short: "ILE", withTestNumber: true},
  [SubmissionState.ACCEPTED]: {color: "green", label: "Принято", short: "AC"},
  [SubmissionState.DISQUALIFIED]: {color: "red", label: "Дисквалифицировано", short: "DQ"},
};

const parseStateNum = (state?: number | string): number | undefined =>
  typeof state === "string" ? parseInt(state, 10) : state;

export const StateColor = (state?: number | string): string => {
  const stateNum = parseStateNum(state);
  return stateNum !== undefined ? (VERDICT_META[stateNum]?.color ?? "gray") : "gray";
};

// Pretests mark verdicts that system testing will replace after the contest.
export const StateString = (state?: number | string, failedTest?: number | null, pretests?: boolean): string => {
  const stateNum = parseStateNum(state);
  if (stateNum === undefined) {
    return "Неизвестно";
  }
  if (stateNum === SubmissionState.ACCEPTED) {
    return pretests ? "Претесты пройдены" : "Принято";
  }
  const meta = VERDICT_META[stateNum];
  if (!meta) {
    return "Неизвестно";
  }
  const showTest = meta.withTestNumber || stateNum === SubmissionState.INTERNAL_ERROR;
  if (showTest && failedTest !== null && failedTest !== undefined && failedTest > 0) {
    return `${meta.label} на ${pretests ? "претесте" : "тесте"} ${failedTest}`;
  }
  return meta.label;
};

export const ShortVerdictString = (state?: number | string, failedTest?: number | null, pretests?: boolean): string => {
  const stateNum = parseStateNum(state);
  if (stateNum === undefined) {
    return "—";
  }
  if (stateNum === SubmissionState.ACCEPTED) {
    return pretests ? "PP" : "AC";
  }
  const meta = VERDICT_META[stateNum];
  if (!meta) {
    return "—";
  }
  const testSuffix = meta.withTestNumber && failedTest !== null && failedTest !== undefined && failedTest > 0
    ? `${failedTest}`
    : "";
  return `${meta.short}${testSuffix}`;
};

export const TimeBeautify = (timestamp?: string): string => {
  if (!timestamp) {
    return "—";
  }
  
  try {
    const date = new Date(timestamp);
    return date.toLocaleString("ru-RU", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  } catch {
    return timestamp;
  }
};

export const formatDate = (isoDate: string | undefined): string => {
  if (!isoDate) {
    return "—";
  }
  
  try {
    const date = new Date(isoDate);
    
    if (isNaN(date.getTime())) {
      return "—";
    }
    
    // Preserve the calendar date across client time zones.
    const day = String(date.getUTCDate()).padStart(2, '0');
    const month = String(date.getUTCMonth() + 1).padStart(2, '0');
    const year = date.getUTCFullYear();
    return `${day}.${month}.${year}`;
  } catch {
    return "—";
  }
};

export const ProblemTitle = (position?: number, title?: string): string => {
  const letter = numberToLetters(position);
  return title ? `${letter}. ${title}` : letter;
};

export const parsePage = (value: unknown): number | null => {
  if (value === undefined) {
    return 1;
  }

  const num = Number(value);
  if (Number.isInteger(num) && num > 0) {
    return num;
  }

  return null;
};
