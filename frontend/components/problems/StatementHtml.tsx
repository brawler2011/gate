import katex from "katex";
import {useLayoutEffect, useRef, type ReactNode} from "react";

import "katex/dist/katex.min.css";

export type AssetUrl = (name: string) => string | undefined;

const entities: Record<string, string> = {"&amp;": "&", "&lt;": "<", "&gt;": ">", "&#34;": "\"", "&#39;": "'", "&quot;": "\""};

const assetName = (src: string): string => {
  const name = src.replace(/&(amp|lt|gt|quot|#34|#39);/g, (entity) => entities[entity]);
  try {
    return decodeURIComponent(name);
  } catch {
    return name;
  }
};

const attribute = (value: string): string => value.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll("\"", "&#34;");

// The backend sanitized the HTML, writes src first and names the asset exactly; browsers show PDF images only as links.
const withAssets = (html: string, assetUrl?: AssetUrl): string =>
  html.replace(/<img src="([^"]*)"([^>]*)>/g, (_, src: string, rest: string) => {
    const name = assetName(src);
    const url = assetUrl?.(name);
    if (url && name.toLowerCase().endsWith(".pdf")) {
      return `<a href="${attribute(url)}" target="_blank" rel="noreferrer">${attribute(name)}</a>`;
    }
    return url ? `<img src="${attribute(url)}"${rest}>` : `<img${rest}>`;
  });

const delimiters = /^\\[([]|\\[)\]]$/g;

export const StatementHtml = ({html, assetUrl}: {html: string; assetUrl?: AssetUrl}): ReactNode => {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    ref.current?.querySelectorAll<HTMLElement>("span.math").forEach((element) => {
      // Effects can replay on already rendered math, so keep the source.
      element.dataset.tex ??= (element.textContent ?? "").replace(delimiters, "");
      // renderToString, unlike render, also works in quirks-mode documents.
      element.innerHTML = katex.renderToString(element.dataset.tex, {
        throwOnError: false,
        displayMode: element.classList.contains("display"),
      });
    });
  }, [html]);
  return <div className="content" ref={ref} dangerouslySetInnerHTML={{__html: withAssets(html, assetUrl)}} />;
};
