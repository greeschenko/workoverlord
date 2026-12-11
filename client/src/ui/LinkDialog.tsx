import { useEffect, useState } from "react";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { api } from "../api/client";
import type { Attachment } from "../api/types";

interface Props {
  open: boolean;
  noteID: string | null;
  onAdded: (attachment: Attachment) => void;
  onClose: () => void;
}

// External links are first-class attachments: URL plus optional title. The
// server resolves preview metadata (or falls back to the domain) and caches
// the image, but a preview failure never blocks adding the link.
export function LinkDialog({ open, noteID, onAdded, onClose }: Props) {
  const [url, setUrl] = useState("");
  const [title, setTitle] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setUrl("");
    setTitle("");
    setError(null);
    setBusy(false);
  }, [open]);

  const add = async () => {
    if (!noteID || url.trim() === "") return;
    setBusy(true);
    setError(null);
    try {
      const attachment = await api.createLink(noteID, url.trim(), title.trim() || undefined);
      onAdded(attachment);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onClose={busy ? undefined : onClose} fullWidth maxWidth="sm" data-testid="link-dialog">
      <DialogTitle>Add external link</DialogTitle>
      <DialogContent dividers>
        <TextField
          autoFocus
          fullWidth
          size="small"
          label="URL"
          placeholder="https://www.youtube.com/watch?v=…"
          value={url}
          onChange={(event) => setUrl(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !event.shiftKey) {
              event.preventDefault();
              void add();
            }
          }}
          slotProps={{ htmlInput: { "data-testid": "link-url" } }}
        />
        <TextField
          fullWidth
          size="small"
          label="Title (optional)"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          sx={{ mt: 2 }}
          slotProps={{ htmlInput: { "data-testid": "link-title" } }}
        />
        <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 1.5 }}>
          YouTube, Google Maps and generic pages get a preview card. Map links
          also extract coordinates; cloud-forbidden notes never trigger a fetch.
        </Typography>
        {error && (
          <Alert severity="error" sx={{ mt: 2 }} data-testid="link-error">
            {error}
          </Alert>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={busy}>Cancel</Button>
        <Button
          variant="contained"
          onClick={() => void add()}
          disabled={busy || url.trim() === "" || !noteID}
          data-testid="link-add"
        >
          {busy ? "Adding…" : "Add link"}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
