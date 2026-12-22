import type { MouseEvent } from "react";
import Box from "@mui/material/Box";
import type { WikiLinkStatus } from "../api/types";
import { renderMarkdownHtml } from "../markdown/markdown";

interface Props {
  body: string;
  emptyText?: string;
  /** Enables wiki-link rendering and click handling (detail Body / Preview). */
  resolveWiki?: (target: string) => WikiLinkStatus;
  onWikiLink?: (target: string) => void;
}

// Formatted, read-only markdown. Rendering is our own escaped HTML (no raw
// HTML passthrough), so it is safe by construction. Shared by the full preview
// dialog and the detail pseudo-children so both surfaces look the same.
export function MarkdownBody({ body, emptyText = "Empty body", resolveWiki, onWikiLink }: Props) {
  const html = body.trim()
    ? renderMarkdownHtml(body, resolveWiki ? { wikiStatus: resolveWiki } : undefined)
    : `<p><em>${emptyText}</em></p>`;

  const handleClick = (event: MouseEvent<HTMLDivElement>) => {
    if (!onWikiLink) return;
    const target = event.target as Element | null;
    const anchor = target?.closest?.("a.wiki-link[data-wiki-target]");
    if (!anchor) return;
    event.preventDefault();
    const value = anchor.getAttribute("data-wiki-target");
    if (value) onWikiLink(value);
  };

  return (
    <Box
      onClick={onWikiLink ? handleClick : undefined}
      sx={{
        "& h1, & h2, & h3, & h4, & h5, & h6": {
          color: "text.primary",
          lineHeight: 1.3,
          mt: 2,
          mb: 1,
        },
        "& h1": { fontSize: "1.5rem" },
        "& h2": { fontSize: "1.3rem" },
        "& h3": { fontSize: "1.15rem" },
        "& p": { my: 1, color: "text.primary" },
        "& ul, & ol": { pl: 3, my: 1 },
        "& li": { color: "text.primary" },
        "& blockquote": {
          borderLeft: 3,
          borderColor: "divider",
          ml: 0,
          pl: 2,
          color: "text.secondary",
          fontStyle: "italic",
        },
        "& pre": {
          bgcolor: "background.default",
          p: 1.5,
          borderRadius: 1,
          overflowX: "auto",
        },
        "& code": { fontFamily: "monospace", color: "warning.main" },
        "& a": { color: "secondary.main" },
        "& a.wiki-link": {
          color: "secondary.main",
          textDecoration: "underline",
          cursor: onWikiLink ? "pointer" : "default",
        },
        "& a.wiki-link-missing": {
          color: "text.disabled",
          textDecorationStyle: "dashed",
        },
        "& a.wiki-link-ambiguous": {
          color: "warning.main",
          textDecorationStyle: "wavy",
        },
      }}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
