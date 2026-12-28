import {HighlightStyle, LanguageSupport, StreamLanguage, type Language} from "@codemirror/language";
import {highlightTree, tagHighlighter, tags} from "@lezer/highlight";
import {useQuery} from "@tanstack/react-query";

import type {CSSProperties} from "react";

export type LoadedLanguage = Language | LanguageSupport;

type LanguageLoader = () => Promise<LoadedLanguage>;

// Covers every `syntax` value declared in judge/langs.toml.
export const judgeLanguageLoaders: Record<string, LanguageLoader> = {
  c: async () => (await import("@codemirror/lang-cpp")).cpp(),
  cpp: async () => (await import("@codemirror/lang-cpp")).cpp(),
  csharp: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/clike")).csharp),
  d: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/d")).d),
  go: async () => (await import("@codemirror/lang-go")).go(),
  haskell: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/haskell")).haskell),
  java: async () => (await import("@codemirror/lang-java")).java(),
  javascript: async () => (await import("@codemirror/lang-javascript")).javascript(),
  kotlin: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/clike")).kotlin),
  ocaml: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/mllike")).oCaml),
  pascal: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/pascal")).pascal),
  perl: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/perl")).perl),
  php: async () => (await import("@codemirror/lang-php")).php({plain: true}),
  python: async () => (await import("@codemirror/lang-python")).python(),
  ruby: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/ruby")).ruby),
  rust: async () => (await import("@codemirror/lang-rust")).rust(),
  scala: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/clike")).scala),
};

const extraLanguageLoaders: Record<string, LanguageLoader> = {
  latex: async () => StreamLanguage.define((await import("@codemirror/legacy-modes/mode/stex")).stex),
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

export const gateHighlightStyle = HighlightStyle.define([
  {tag: [tags.comment, tags.lineComment, tags.blockComment], color: "var(--gate-syntax-comment)", fontStyle: "italic"},
  {tag: [tags.keyword, tags.operatorKeyword, tags.definitionKeyword], color: "var(--gate-syntax-keyword)"},
  {tag: [tags.controlKeyword, tags.moduleKeyword, tags.tagName], color: "var(--gate-syntax-control)"},
  {tag: [tags.string, tags.special(tags.string)], color: "var(--gate-syntax-string)"},
  {tag: [tags.number, tags.bool, tags.null], color: "var(--gate-syntax-number)"},
  {tag: [tags.function(tags.variableName), tags.function(tags.propertyName)], color: "var(--gate-syntax-function)"},
  {tag: [tags.typeName, tags.className, tags.namespace, tags.atom], color: "var(--gate-syntax-type)"},
  {tag: [tags.variableName, tags.propertyName], color: "var(--gate-syntax-variable)"},
  {tag: [tags.punctuation, tags.bracket], color: "var(--gate-syntax-punctuation)"},
  {tag: [tags.heading], color: "var(--gate-syntax-keyword)", fontWeight: "600"},
  {tag: [tags.emphasis], fontStyle: "italic"},
  {tag: [tags.strong], fontWeight: "600"},
]);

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
  const parser = loaded instanceof LanguageSupport ? loaded.language.parser : loaded.parser;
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
