import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import type { WikiLinkStatus } from "../api/types";
import { renderMarkdownText } from "../markdown/markdown";
import { CopyBodyButton } from "./CopyBodyButton";
import { MarkdownBody } from "./MarkdownBody";

interface Props {
  open: boolean;
  title: string;
  body: string;
  onClose: () => void;
  onCopied?: () => void;
  resolveWiki?: (target: string) => WikiLinkStatus;
  onWikiLink?: (target: string) => void;
}

// Read-only, formatted view of the whole note body. Text is selectable for
// partial copies; the action copies the full body as plain text.
export function MarkdownPreviewDialog({
  open,
  title,
  body,
  onClose,
  onCopied,
  resolveWiki,
  onWikiLink,
}: Props) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md">
      <DialogTitle>{title}</DialogTitle>
      <DialogContent dividers>
        <Box data-testid="preview-body" sx={{ userSelect: "text", cursor: "text" }}>
          <MarkdownBody body={body} resolveWiki={resolveWiki} onWikiLink={onWikiLink} />
        </Box>
      </DialogContent>
      <DialogActions>
        <CopyBodyButton
          text={renderMarkdownText(body)}
          testId="copy-body-preview"
          onCopied={onCopied}
        />
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}
