import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import { MarkdownBody } from "./MarkdownBody";

interface Props {
  open: boolean;
  title: string;
  body: string;
  onClose: () => void;
}

// Read-only, formatted view of the whole note body.
export function MarkdownPreviewDialog({ open, title, body, onClose }: Props) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md">
      <DialogTitle>{title}</DialogTitle>
      <DialogContent dividers>
        <MarkdownBody body={body} />
      </DialogContent>
    </Dialog>
  );
}
