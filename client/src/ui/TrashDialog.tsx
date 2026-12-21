import { useCallback, useEffect, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import IconButton from "@mui/material/IconButton";
import LinearProgress from "@mui/material/LinearProgress";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Tab from "@mui/material/Tab";
import Tabs from "@mui/material/Tabs";
import Typography from "@mui/material/Typography";
import CloseIcon from "@mui/icons-material/Close";
import DeleteSweepIcon from "@mui/icons-material/DeleteSweep";
import RestoreIcon from "@mui/icons-material/Restore";
import { api } from "../api/client";
import type { TrashAttachment, TrashView } from "../api/types";

interface Props {
  open: boolean;
  onClose: () => void;
  /** Called after a restore/GC so the active graph reloads. */
  onRestored?: () => void;
  onNotice?: (message: string) => void;
}

type TrashTab = "notes" | "attachments";

function formatWhen(value?: string): string {
  if (!value) return "unknown time";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function attachmentKind(attachment: TrashAttachment): string {
  return attachment.kind ?? "file";
}

// Trash lists soft-deleted notes and attachments; restoring uses the same
// endpoints as undo. Deleting never hard-deletes notes: GC only purges old
// attachment tombstones/blobs.
export function TrashDialog({ open, onClose, onRestored, onNotice }: Props) {
  const [view, setView] = useState<TrashView | null>(null);
  const [tab, setTab] = useState<TrashTab>("notes");
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [gcResult, setGcResult] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setView(await api.trash());
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setTab("notes");
    setGcResult(null);
    setError(null);
    void load();
  }, [open, load]);

  // Restoring removes the focused row button, which can drop focus outside
  // the dialog; keep Escape closing Trash even after that.
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || busy !== null) return;
      event.preventDefault();
      onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, busy, onClose]);

  const restoreNote = async (id: string) => {
    setBusy(`note:${id}`);
    setError(null);
    try {
      await api.restoreNote(id);
      await load();
      onRestored?.();
      onNotice?.("Note restored");
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const restoreAttachment = async (id: string) => {
    setBusy(`attachment:${id}`);
    setError(null);
    try {
      await api.restoreAttachment(id);
      await load();
      onRestored?.();
      onNotice?.("Attachment restored");
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const runGC = async () => {
    setBusy("gc");
    setError(null);
    try {
      const report = await api.runGC();
      setGcResult(
        `Purged ${report.purged_attachments} attachments, ${report.deleted_blobs} blobs (${report.freed_bytes} bytes freed).`,
      );
      await load();
      onRestored?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const notes = view?.notes ?? [];
  const attachments = view?.attachments ?? [];
  const empty = tab === "notes" ? notes.length === 0 : attachments.length === 0;

  return (
    <Dialog open={open} onClose={busy ? undefined : onClose} fullWidth maxWidth="md" data-testid="trash-dialog">
      <DialogTitle sx={{ display: "flex", alignItems: "center", gap: 1 }}>
        <Box component="span" sx={{ flex: 1 }}>
          Trash
        </Box>
        <IconButton size="small" onClick={onClose} disabled={busy !== null} aria-label="close trash">
          <CloseIcon fontSize="small" />
        </IconButton>
      </DialogTitle>
      <DialogContent dividers sx={{ minHeight: 260 }}>
        <Tabs value={tab} onChange={(_event, value: TrashTab) => setTab(value)} sx={{ mb: 1 }}>
          <Tab
            value="notes"
            label={`Notes (${notes.length})`}
            data-testid="trash-tab-notes"
          />
          <Tab
            value="attachments"
            label={`Attachments (${attachments.length})`}
            data-testid="trash-tab-attachments"
          />
        </Tabs>
        {loading && <LinearProgress sx={{ mb: 1 }} />}
        {error && (
          <Alert severity="error" sx={{ mb: 1 }} data-testid="trash-error">
            {error}
          </Alert>
        )}
        {empty ? (
          <Typography variant="body2" color="text.secondary" data-testid="trash-empty">
            {tab === "notes" ? "No deleted notes." : "No deleted attachments."}
          </Typography>
        ) : tab === "notes" ? (
          <List dense disablePadding data-testid="trash-notes">
            {notes.map((note) => (
              <ListItem key={note.id} data-testid="trash-note-row" disableGutters sx={{ gap: 1, py: 0.75 }}>
                <ListItemText
                  primary={note.title}
                  secondary={`${note.type} · deleted ${formatWhen(note.deleted_at)}`}
                />
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={<RestoreIcon />}
                  disabled={busy !== null}
                  onClick={() => void restoreNote(note.id)}
                  data-testid="trash-restore-note"
                >
                  Restore
                </Button>
              </ListItem>
            ))}
          </List>
        ) : (
          <List dense disablePadding data-testid="trash-attachments">
            {attachments.map((attachment) => (
              <ListItem
                key={attachment.id}
                data-testid="trash-attachment-row"
                disableGutters
                sx={{ gap: 1, py: 0.75 }}
              >
                <ListItemText
                  primary={attachment.filename}
                  secondary={`${attachmentKind(attachment)} · owner: ${
                    attachment.owner_title ?? attachment.note_id
                  }${attachment.owner_deleted ? " (deleted)" : ""} · deleted ${formatWhen(attachment.deleted_at)}`}
                />
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={<RestoreIcon />}
                  disabled={busy !== null}
                  onClick={() => void restoreAttachment(attachment.id)}
                  data-testid="trash-restore-attachment"
                >
                  Restore
                </Button>
              </ListItem>
            ))}
          </List>
        )}
        {gcResult && (
          <Alert severity="info" sx={{ mt: 2 }} data-testid="trash-gc-result">
            {gcResult}
          </Alert>
        )}
      </DialogContent>
      <DialogActions sx={{ justifyContent: "space-between", gap: 1, flexWrap: "wrap" }}>
        <Button
          size="small"
          startIcon={<DeleteSweepIcon />}
          disabled={busy !== null}
          onClick={() => void runGC()}
          data-testid="trash-gc"
        >
          {busy === "gc" ? "Purging…" : "Purge expired attachments"}
        </Button>
        <Button onClick={onClose} disabled={busy !== null}>
          Close
        </Button>
      </DialogActions>
    </Dialog>
  );
}
