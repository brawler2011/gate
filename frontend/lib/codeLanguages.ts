import {highlightTree, tagHighlighter, tags} from "@lezer/highlight";
import {useQuery} from "@tanstack/react-query";

import type {Language, LanguageSupport, StreamParser} from "@codemirror/language";
import type {CSSProperties} from "react";

export type LoadedLanguage = Language | LanguageSupport;

type LanguageLoader = () => Promise<LoadedLanguage>;

const loadStream = async <T,>(
  load: () => Promise<T>,
  pick: (mod: T) => StreamParser<unknown>,
): Promise<LoadedLanguage> => {
  const [{StreamLanguage}, mod] = await Promise.all([import("@codemirror/language"), load()]);
  return StreamLanguage.define(pick(mod));
};

// Covers every `syntax` value declared in judge/langs.toml.
export const judgeLanguageLoaders: Record<string, LanguageLoader> = {
  c: async () => (await import("@codemirror/lang-cpp")).cpp(),
  cpp: async () => (await import("@codemirror/lang-cpp")).cpp(),
  csharp: () => loadStream(() => import("@codemirror/legacy-modes/mode/clike"), (m) => m.csharp),
  d: () => loadStream(() => import("@codemirror/legacy-modes/mode/d"), (m) => m.d),
  go: async () => (await import("@codemirror/lang-go")).go(),
  haskell: () => loadStream(() => import("@codemirror/legacy-modes/mode/haskell"), (m) => m.haskell),
  java: async () => (await import("@codemirror/lang-java")).java(),
  javascript: async () => (await import("@codemirror/lang-javascript")).javascript(),
  kotlin: () => loadStream(() => import("@codemirror/legacy-modes/mode/clike"), (m) => m.kotlin),
  ocaml: () => loadStream(() => import("@codemirror/legacy-modes/mode/mllike"), (m) => m.oCaml),
  pascal: () => loadStream(() => import("@codemirror/legacy-modes/mode/pascal"), (m) => m.pascal),
  perl: () => loadStream(() => import("@codemirror/legacy-modes/mode/perl"), (m) => m.perl),
  php: async () => (await import("@codemirror/lang-php")).php({plain: true}),
  python: async () => (await import("@codemirror/lang-python")).python(),
  ruby: () => loadStream(() => import("@codemirror/legacy-modes/mode/ruby"), (m) => m.ruby),
  rust: async () => (await import("@codemirror/lang-rust")).rust(),
  scala: () => loadStream(() => import("@codemirror/legacy-modes/mode/clike"), (m) => m.scala),
};

const extraLanguageLoaders: Record<string, LanguageLoader> = {
  latex: () => loadStream(() => import("@codemirror/legacy-modes/mode/stex"), (m) => m.stex),
  markdown: async () => (await import("@codemirror/lang-markdown")).markdown(),
  typescript: async () => (await import("@codemirror/lang-javascript")).javascript({typescript: true}),
};

const allLanguageLoaders: Record<string, LanguageLoader> = {
  ...judgeLanguageLoaders,
  ...extraLanguageLoaders,
};

const normalizeLanguageKey = (lang?: string): string | null => {
  const key = (lang ?? "").trim().toLowerCase();
  if (!key) {
    return null;
  }
  if (key in allLanguageLoaders) {
    return key;
  }
  if (key.includes("cpp") || key.includes("c++") || key.endsWith(".cpp") || key.endsWith(".hpp") || key.endsWith(".h") || key.endsWith(".c") || key.includes("gcc") || key.includes("clang")) {
    return "cpp";
  }
  if (key.includes("py") || key.includes("python")) {
    return "python";
  }
  if (key.includes("rust") || key.endsWith(".rs")) {
    return "rust";
  }
  if (key.includes("java") && !key.includes("javascript")) {
    return "java";
  }
  if (key.startsWith("go") || key.endsWith(".go")) {
    return "go";
  }
  if (key.includes("ts") || key.endsWith(".tsx")) {
    return "typescript";
  }
  if (key.includes("js") || key.includes("node")) {
    return "javascript";
  }
  if (key === "tex" || key.endsWith(".tex") || key.endsWith(".ltx")) {
    return "latex";
  }
  if (key.includes("md") || key.includes("markdown")) {
    return "markdown";
  }
  return null;
};

const languageCache = new Map<string, LoadedLanguage>();

const loadLanguage = async (key: string): Promise<LoadedLanguage | null> => {
  const cached = languageCache.get(key);
  if (cached) {
    return cached;
  }
  const loader = allLanguageLoaders[key];
  if (!loader) {
    return null;
  }
  const loaded = await loader();
  languageCache.set(key, loaded);
  return loaded;
};

export const useCodeLanguage = (lang?: string): LoadedLanguage | null => {
  const key = normalizeLanguageKey(lang);
  const {data} = useQuery({
    queryKey: ["code-language", key],
    queryFn: () => (key ? loadLanguage(key) : Promise.resolve(null)),
    enabled: key !== null,
    staleTime: Infinity,
  });
  return data ?? (key ? (languageCache.get(key) ?? null) : null);
};

const tokenStyles: Record<string, CSSProperties> = {
  comment: {color: "var(--gate-syntax-comment)", fontStyle: "italic"},
  keyword: {color: "var(--gate-syntax-keyword)"},
  control: {color: "var(--gate-syntax-control)"},
  string: {color: "var(--gate-syntax-string)"},
  number: {color: "var(--gate-syntax-number)"},
  fn: {color: "var(--gate-syntax-function)"},
  type: {color: "var(--gate-syntax-type)"},
  variable: {color: "var(--gate-syntax-variable)"},
  punctuation: {color: "var(--gate-syntax-punctuation)"},
};

const staticHighlighter = tagHighlighter([
  {tag: [tags.comment, tags.lineComment, tags.blockComment], class: "comment"},
  {tag: [tags.keyword, tags.operatorKeyword, tags.definitionKeyword], class: "keyword"},
  {tag: [tags.controlKeyword, tags.moduleKeyword, tags.tagName], class: "control"},
  {tag: [tags.string, tags.special(tags.string)], class: "string"},
  {tag: [tags.number, tags.bool, tags.null], class: "number"},
  {tag: [tags.function(tags.variableName), tags.function(tags.propertyName)], class: "fn"},
  {tag: [tags.typeName, tags.className, tags.namespace, tags.atom], class: "type"},
  {tag: [tags.variableName, tags.propertyName], class: "variable"},
  {tag: [tags.punctuation, tags.bracket], class: "punctuation"},
]);

export type TokenSpan = {
  text: string;
  style?: CSSProperties;
};

export const highlightToLines = (code: string, loaded: LoadedLanguage | null): TokenSpan[][] => {
  if (!loaded) {
    return code.split("\n").map((line) => (line.length > 0 ? [{text: line}] : []));
  }
  const parser = "language" in loaded ? loaded.language.parser : loaded.parser;
  const tree = parser.parse(code);
  const lines: TokenSpan[][] = [[]];

  const pushText = (value: string, style?: CSSProperties) => {
    const parts = value.split("\n");
    for (let i = 0; i < parts.length; i++) {
      if (i > 0) {
        lines.push([]);
      }
      const segment = parts[i];
      if (segment.length > 0) {
        lines[lines.length - 1].push(style ? {text: segment, style} : {text: segment});
      }
    }
  };

  let pos = 0;
  highlightTree(tree, staticHighlighter, (from, to, classes) => {
    if (from > pos) {
      pushText(code.slice(pos, from));
    }
    const style = tokenStyles[classes.split(" ")[0]];
    pushText(code.slice(from, to), style);
    pos = to;
  });
  if (pos < code.length) {
    pushText(code.slice(pos));
  }
  return lines;
};
