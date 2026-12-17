import Box from "@mui/material/Box";
import { renderMarkdownHtml } from "../markdown/markdown";

interface Props {
  body: string;
  emptyText?: string;
}

// Formatted, read-only markdown. Rendering is our own escaped HTML (no raw
// HTML passthrough), so it is safe by construction. Shared by the full preview
// dialog and the detail pseudo-children so both surfaces look the same.
export function MarkdownBody({ body, emptyText = "Empty body" }: Props) {
  const html = body.trim()
    ? renderMarkdownHtml(body)
    : `<p><em>${emptyText}</em></p>`;

  return (
    <Box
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
      }}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
