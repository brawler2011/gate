import {defaultKeymap, history, historyKeymap, indentWithTab, redo, undo} from "@codemirror/commands";
import {cpp} from "@codemirror/lang-cpp";
import {go} from "@codemirror/lang-go";
import {java} from "@codemirror/lang-java";
import {javascript} from "@codemirror/lang-javascript";
import {markdown} from "@codemirror/lang-markdown";
import {python} from "@codemirror/lang-python";
import {rust} from "@codemirror/lang-rust";
import {bracketMatching, HighlightStyle, indentOnInput, StreamLanguage, syntaxHighlighting, type Language, type LanguageSupport} from "@codemirror/language";
import {stex} from "@codemirror/legacy-modes/mode/stex";
import {openSearchPanel, searchKeymap} from "@codemirror/search";
import {Annotation, Compartment, EditorState} from "@codemirror/state";
import {drawSelection, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, placeholder as cmPlaceholder} from "@codemirror/view";
import {tags} from "@lezer/highlight";
import {useEffect, useRef, type ReactNode} from "react";

type Props = {
  value: string;
  onChange: (value: string) => void;
  language?: string;
  accessibleLabel?: string;
  lineWrapping?: boolean;
  readOnly?: boolean;
  placeholder?: string;
  minHeight?: number;
  maxHeight?: number;
  onSave?: () => void;
};

const isTestDom = (): boolean => typeof window !== "undefined" && "happyDOM" in window;
const externalSync = Annotation.define<boolean>();
const normalizeEol = (s: string): string => s.replace(/\r\n?/g, "\n");

const latexLanguage = StreamLanguage.define(stex);

const resolveLanguage = (lang?: string): Language | LanguageSupport | null => {
  const key = (lang ?? "").toLowerCase();
  if (!key) {
    return null;
  }
  if (key.includes("cpp") || key.includes("c++") || key === "c" || key.endsWith(".cpp") || key.endsWith(".h") || key.endsWith(".hpp") || key.endsWith(".c") || key.includes("gcc") || key.includes("clang")) {
    return cpp();
  }
  if (key.includes("py") || key.includes("python")) {
    return python();
  }
  if (key.includes("rust") || key.endsWith(".rs")) {
    return rust();
  }
  if (key.includes("java") && !key.includes("javascript")) {
    return java();
  }
  if (key === "go" || key.startsWith("go") || key.endsWith(".go")) {
    return go();
  }
  if (key.includes("js") || key.includes("ts") || key.includes("node")) {
    return javascript({typescript: key.includes("ts")});
  }
  if (key === "tex" || key === "latex" || key.endsWith(".tex") || key.endsWith(".ltx")) {
    return latexLanguage;
  }
  if (key.includes("md") || key.includes("markdown")) {
    return markdown();
  }
  return null;
};

const gateHighlight = HighlightStyle.define([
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

const makeTheme = (minHeight: number, maxHeight?: number) =>
  EditorView.theme({
    "&": {
      backgroundColor: "var(--gate-bg-editor)",
      color: "var(--gate-text-primary)",
      border: "1px solid var(--gate-border)",
      borderRadius: "var(--gate-radius-sm)",
      fontFamily: "var(--mantine-font-family-monospace)",
      fontSize: "13px",
      lineHeight: "1.55",
      overflow: "hidden",
    },
    "&.cm-focused": {
      outline: "none",
      borderColor: "var(--gate-accent)",
    },
    ".cm-scroller": {
      fontFamily: "var(--mantine-font-family-monospace)",
      minHeight: `${minHeight}px`,
      ...(maxHeight ? {maxHeight: `${maxHeight}px`} : {}),
      overflow: "auto",
      alignItems: "stretch !important",
    },
    ".cm-content": {
      padding: "8px 0",
      minHeight: `${minHeight}px`,
      caretColor: "var(--gate-accent)",
    },
    ".cm-line": {
      padding: "0 10px",
    },
    ".cm-gutters": {
      backgroundColor: "var(--gate-bg-surface-subtle)",
      color: "var(--gate-text-muted)",
      borderRight: "1px solid var(--gate-border-subtle)",
      userSelect: "none",
      minWidth: "40px",
      height: "auto",
      minHeight: `${minHeight}px !important`,
      alignSelf: "stretch",
    },
    ".cm-lineNumbers .cm-gutterElement": {
      padding: "0 8px 0 6px",
      fontSize: "12px",
    },
    ".cm-activeLine": {
      backgroundColor: "color-mix(in srgb, var(--gate-bg-hover) 65%, transparent)",
    },
    ".cm-activeLineGutter": {
      backgroundColor: "var(--gate-bg-hover)",
      color: "var(--gate-text-primary)",
    },
    ".cm-selectionBackground, &.cm-focused .cm-selectionBackground": {
      backgroundColor: "color-mix(in srgb, var(--gate-accent) 26%, transparent)",
    },
    ".cm-cursor": {
      borderLeftColor: "var(--gate-accent)",
    },
    ".cm-placeholder": {
      color: "var(--gate-text-muted)",
    },
  });

export const CodeEditor = ({
  value,
  onChange,
  language,
  accessibleLabel,
  lineWrapping = false,
  readOnly = false,
  placeholder,
  minHeight = 320,
  maxHeight = 680,
  onSave,
}: Props): ReactNode => {
  const hostRef = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const langComp = useRef(new Compartment());
  const readOnlyComp = useRef(new Compartment());
  const onChangeRef = useRef(onChange);
  const onSaveRef = useRef(onSave);
  useEffect(() => {
    onChangeRef.current = onChange;
    onSaveRef.current = onSave;
  }, [onChange, onSave]);

  const testEnv = isTestDom();

  useEffect(() => {
    if (testEnv || !hostRef.current) {
      return;
    }
    const langExt = resolveLanguage(language);
    const state = EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(),
        highlightActiveLineGutter(),
        highlightActiveLine(),
        history(),
        drawSelection(),
        indentOnInput(),
        bracketMatching(),
        syntaxHighlighting(gateHighlight),
        makeTheme(minHeight, maxHeight),
        ...(lineWrapping ? [EditorView.lineWrapping] : []),
        ...(accessibleLabel ? [EditorView.contentAttributes.of({"aria-label": accessibleLabel})] : []),
        langComp.current.of(langExt ? [langExt] : []),
        readOnlyComp.current.of(EditorState.readOnly.of(readOnly)),
        ...(placeholder ? [cmPlaceholder(placeholder)] : []),
        // Match physical key codes (event.code) so Mod+S/F/Z/Y work on any keyboard layout (e.g. Russian).
        EditorView.domEventHandlers({
          keydown: (event, view) => {
            if (!(event.ctrlKey || event.metaKey) || event.altKey) {
              return false;
            }
            if (!event.shiftKey && event.code === "KeyS") {
              event.preventDefault();
              onSaveRef.current?.();
              return true;
            }
            if (!event.shiftKey && event.code === "KeyF") {
              event.preventDefault();
              openSearchPanel(view);
              return true;
            }
            if (event.code === "KeyZ") {
              event.preventDefault();
              if (event.shiftKey) {
                redo(view);
              } else {
                undo(view);
              }
              return true;
            }
            if (!event.shiftKey && event.code === "KeyY") {
              event.preventDefault();
              redo(view);
              return true;
            }
            return false;
          },
        }),
        keymap.of([
          indentWithTab,
          ...defaultKeymap,
          ...historyKeymap,
          ...searchKeymap,
        ]),
        EditorView.updateListener.of((update) => {
          if (update.docChanged && !update.transactions.some((tr) => tr.annotation(externalSync))) {
            onChangeRef.current(update.state.doc.toString());
          }
        }),
      ],
    });
    const view = new EditorView({state, parent: hostRef.current});
    viewRef.current = view;
    return () => {
      view.destroy();
      viewRef.current = null;
    };
    // Re-create only when layout bounds change; doc/lang/readOnly update incrementally below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [testEnv, minHeight, maxHeight, accessibleLabel, lineWrapping]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) {
      return;
    }
    const current = view.state.doc.toString();
    const next = normalizeEol(value);
    if (current !== next) {
      view.dispatch({
        changes: {from: 0, to: current.length, insert: next},
        annotations: externalSync.of(true),
      });
    }
  }, [value]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) {
      return;
    }
    const langExt = resolveLanguage(language);
    view.dispatch({effects: langComp.current.reconfigure(langExt ? [langExt] : [])});
  }, [language]);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) {
      return;
    }
    view.dispatch({effects: readOnlyComp.current.reconfigure(EditorState.readOnly.of(readOnly))});
  }, [readOnly]);

  if (testEnv) {
    return (
      <textarea
        aria-label={accessibleLabel}
        spellCheck={false}
        autoCorrect="off"
        autoCapitalize="off"
        value={value}
        readOnly={readOnly}
        placeholder={placeholder}
        onChange={(e) => onChange(e.currentTarget.value)}
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.code === "KeyS") {
            e.preventDefault();
            onSave?.();
          }
        }}
        style={{
          width: "100%",
          minHeight,
          fontFamily: "var(--mantine-font-family-monospace)",
          fontSize: 13,
        }}
      />
    );
  }

  return <div ref={hostRef} />;
};
