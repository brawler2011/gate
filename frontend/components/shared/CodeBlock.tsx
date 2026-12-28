import {useMemo, type ReactNode} from "react";

import {highlightToLines, useCodeLanguage, type TokenSpan} from "@/lib/codeLanguages";

import classes from "./CodeBlock.module.css";

interface CodeBlockProps {
  code: string;
  /** Language syntax key from judge/langs.toml; empty means plain text. */
  syntax: string;
}

const CodeBlock = ({code, syntax}: CodeBlockProps): ReactNode => {
  const loaded = useCodeLanguage(syntax);
  const trimmed = code.trim();

  const lines = useMemo<TokenSpan[][]>(() => highlightToLines(trimmed, loaded), [trimmed, loaded]);

  return (
    <pre className={classes.root}>
      <code className={classes.code}>
        {lines.map((spans, lineIndex) => (
          <span key={lineIndex} className={classes.line}>
            <span className={classes.lineNumber} aria-hidden="true">
              {lineIndex + 1}
            </span>
            <span className={classes.lineContent}>
              {spans.length === 0 ? "\n" : spans.map((span, spanIndex) => (
                span.style ? (
                  <span key={spanIndex} style={span.style}>
                    {span.text}
                  </span>
                ) : span.text
              ))}
            </span>
          </span>
        ))}
      </code>
    </pre>
  );
};

export {CodeBlock};
