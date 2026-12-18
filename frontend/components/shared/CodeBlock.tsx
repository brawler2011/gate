import clsx from "clsx";
import {useMemo, type ReactNode} from "react";

import {highlightAst, useGrammar} from "@/lib/highlightCode";

import classes from "./CodeBlock.module.css";
import syntaxClasses from "./syntax.module.css";

import type {Element, Root, Text} from "hast";

interface CodeBlockProps {
  code: string;
  /** Prism grammar name; empty means plain text. */
  syntax: string;
}

type TokenSpan = {
  text: string;
  className?: string;
};

const flattenToLines = (root: Root): TokenSpan[][] => {
  const lines: TokenSpan[][] = [[]];

  const pushText = (value: string, className?: string) => {
    const parts = value.split("\n");
    for (let i = 0; i < parts.length; i++) {
      if (i > 0) {
        lines.push([]);
      }
      const segment = parts[i];
      if (segment.length > 0) {
        lines[lines.length - 1].push({text: segment, className});
      }
    }
  };

  const walk = (node: Root | Element | Text, inheritedClass?: string) => {
    if (node.type === "text") {
      pushText(node.value, inheritedClass);
      return;
    }
    if (node.type === "root") {
      for (const child of node.children) {
        if (child.type === "element" || child.type === "text") {
          walk(child, inheritedClass);
        }
      }
      return;
    }
    if (node.type === "element") {
      const raw = node.properties?.className;
      let ownClass: string | undefined;
      if (Array.isArray(raw)) {
        ownClass = raw.join(" ");
      } else if (typeof raw === "string") {
        ownClass = raw;
      }
      const nextClass = ownClass && inheritedClass ? `${inheritedClass} ${ownClass}` : (ownClass ?? inheritedClass);
      for (const child of node.children) {
        if (child.type === "element" || child.type === "text") {
          walk(child, nextClass);
        }
      }
    }
  };

  walk(root);
  return lines;
};

const CodeBlock = ({code, syntax}: CodeBlockProps): ReactNode => {
  const grammar = useGrammar(syntax);
  const trimmed = code.trim();

  const lines = useMemo<TokenSpan[][]>(() => {
    const ast = highlightAst(trimmed, grammar);
    if (!ast) {
      return trimmed.split("\n").map((line) => (line.length > 0 ? [{text: line}] : []));
    }
    return flattenToLines(ast);
  }, [trimmed, grammar]);

  return (
    <pre className={clsx(classes.root, syntaxClasses.syntax)}>
      <code className={classes.code}>
        {lines.map((spans, lineIndex) => (
          <span key={lineIndex} className={classes.line}>
            <span className={classes.lineNumber} aria-hidden="true">
              {lineIndex + 1}
            </span>
            <span className={classes.lineContent}>
              {spans.length === 0 ? "\n" : spans.map((span, spanIndex) => (
                span.className ? (
                  <span key={spanIndex} className={span.className}>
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
