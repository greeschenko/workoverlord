import Box from "@mui/material/Box";
import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import { renderMarkdownHtml } from "../markdown/markdown";

interface Props {
  open: boolean;
  title: string;
  body: string;
  onClose: () => void;
}

// Read-only, formatted view of the whole note body. Rendering is our own
// escaped HTML (no raw HTML passthrough), so it is safe by construction.
export function MarkdownPreviewDialog({ open, title, body, onClose }: Props) {
  const html = body.trim()
    ? renderMarkdownHtml(body)
    : "<p><em>Empty body</em></p>";

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md">
      <DialogTitle>{title}</DialogTitle>
      <DialogContent dividers>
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
      </DialogContent>
    </Dialog>
  );
}
