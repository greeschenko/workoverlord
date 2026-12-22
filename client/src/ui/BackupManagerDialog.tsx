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
import Typography from "@mui/material/Typography";
import CloseIcon from "@mui/icons-material/Close";
import DownloadIcon from "@mui/icons-material/Download";
import VerifiedIcon from "@mui/icons-material/Verified";
import DeleteSweepIcon from "@mui/icons-material/DeleteSweep";
import AddIcon from "@mui/icons-material/Add";
import { api } from "../api/client";
import type { BackupFileInfo, BackupStatus, BackupVerification } from "../api/types";
import { ConfirmDialog } from "./ConfirmDialog";

interface Props {
  open: boolean;
  onClose: () => void;
  /** Called after create/delete so the toolbar status refreshes. */
  onChanged?: () => void;
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

function formatWhen(value?: string): string {
  if (!value) return "unknown time";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? value : d.toLocaleString();
}

function statusLine(status: BackupStatus | null): string {
  if (!status) return "Backup status unavailable";
  if (!status.enabled) return "Automatic backups disabled (BACKUP_INTERVAL_HOURS=0)";
  const keep = status.keep > 0 ? `keep ${status.keep}` : "keep all";
  const last = status.last_backup_at
    ? `last ${formatWhen(status.last_backup_at)}`
    : "no automatic backup yet";
  return `Automatic backups enabled · every ${status.interval_hours}h · ${keep} · ${last}`;
}

// Backup manager: list/inspect archives produced by the rolling-backup
// scheduler, create one now, verify integrity, download or delete. Live DB
// restore stays an offline operation (documented) to avoid swapping SQLite
// under an active server.
export function BackupManagerDialog({ open, onClose, onChanged }: Props) {
  const [status, setStatus] = useState<BackupStatus | null>(null);
  const [backups, setBackups] = useState<BackupFileInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [verifyResult, setVerifyResult] = useState<BackupVerification | null>(null);
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      const [nextStatus, nextBackups] = await Promise.all([
        api.backupStatus(),
        api.listBackups(),
      ]);
      setStatus(nextStatus);
      setBackups(nextBackups);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setVerifyResult(null);
    setPendingDelete(null);
    void reload();
  }, [open, reload]);

  const createNow = async () => {
    setBusy("create");
    setError(null);
    setVerifyResult(null);
    try {
      await api.createBackupNow();
      await reload();
      onChanged?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const verify = async (name: string) => {
    setBusy(`verify:${name}`);
    setError(null);
    try {
      const report = await api.verifyBackup(name);
      setVerifyResult(report);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const deleteBackup = async (name: string): Promise<string | null> => {
    try {
      await api.deleteBackup(name);
      if (verifyResult?.name === name) setVerifyResult(null);
      await reload();
      onChanged?.();
      return null;
    } catch (err) {
      return err instanceof Error ? err.message : String(err);
    }
  };

  return (
    <>
      <Dialog
        open={open}
        onClose={onClose}
        fullWidth
        maxWidth="md"
        data-testid="backup-manager-dialog"
      >
        <DialogTitle sx={{ display: "flex", alignItems: "center", gap: 1 }}>
          <Box component="span" sx={{ flex: 1 }}>
            Backups
          </Box>
          <IconButton size="small" onClick={onClose} aria-label="close backups">
            <CloseIcon fontSize="small" />
          </IconButton>
        </DialogTitle>
        <DialogContent dividers sx={{ minHeight: 300 }}>
          <Typography variant="body2" color="text.secondary" data-testid="backup-manager-status">
            {statusLine(status)}
          </Typography>
          {status?.last_error && (
            <Alert severity="warning" sx={{ mt: 1 }} data-testid="backup-status-error">
              Last backup error: {status.last_error}
            </Alert>
          )}
          {error && (
            <Alert severity="error" sx={{ mt: 1 }} data-testid="backup-manager-error">
              {error}
            </Alert>
          )}
          {verifyResult && (
            <Alert
              severity={verifyResult.valid ? "success" : "error"}
              sx={{ mt: 1 }}
              data-testid="backup-verify-result"
            >
              {verifyResult.valid
                ? `Archive ${verifyResult.name} is valid (${verifyResult.checked_blobs}/${verifyResult.blob_count} blobs verified).`
                : `Archive ${verifyResult.name} is invalid: ${verifyResult.errors.join("; ")}`}
            </Alert>
          )}
          {loading && <LinearProgress sx={{ mt: 1 }} />}
          {backups.length === 0 ? (
            <Typography variant="body2" color="text.secondary" sx={{ mt: 2 }} data-testid="backup-empty">
              No backup archives yet. Use Create backup now or enable automatic backups.
            </Typography>
          ) : (
            <List dense disablePadding sx={{ mt: 1 }}>
              {backups.map((backup) => {
                const isBusy = busy !== null;
                const verifying = busy === `verify:${backup.name}`;
                return (
                  <ListItem
                    key={backup.name}
                    data-testid="backup-row"
                    disableGutters
                    sx={{ gap: 1, py: 0.75, flexWrap: "wrap" }}
                  >
                    <ListItemText
                      sx={{ minWidth: 220, flex: 1 }}
                      primary={<span data-testid="backup-name">{backup.name}</span>}
                      secondary={`${formatBytes(backup.size)} · ${formatWhen(backup.created_at)}`}
                    />
                    <Button
                      size="small"
                      variant="outlined"
                      startIcon={<VerifiedIcon />}
                      disabled={isBusy}
                      onClick={() => void verify(backup.name)}
                      data-testid="backup-verify"
                    >
                      {verifying ? "Verifying…" : "Verify"}
                    </Button>
                    <Button
                      size="small"
                      variant="outlined"
                      startIcon={<DownloadIcon />}
                      component="a"
                      href={api.backupDownloadURL(backup.name)}
                      data-testid="backup-download"
                    >
                      Download
                    </Button>
                    <Button
                      size="small"
                      variant="outlined"
                      color="error"
                      startIcon={<DeleteSweepIcon />}
                      disabled={isBusy}
                      onClick={() => setPendingDelete(backup.name)}
                      data-testid="backup-delete"
                    >
                      Delete
                    </Button>
                  </ListItem>
                );
              })}
            </List>
          )}
          <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 2 }}>
            Restoring a backup is an offline operation: stop the server, extract
            the archive into a clean directory and start with DB_PATH/BLOB_DIR
            pointing there.
          </Typography>
        </DialogContent>
        <DialogActions sx={{ justifyContent: "space-between" }}>
          <Button
            variant="outlined"
            startIcon={<AddIcon />}
            disabled={busy !== null || loading}
            onClick={() => void createNow()}
            data-testid="backup-create-now"
          >
            {busy === "create" ? "Creating…" : "Create backup now"}
          </Button>
          <Button onClick={onClose}>Close</Button>
        </DialogActions>
      </Dialog>
      <ConfirmDialog
        open={pendingDelete !== null}
        title="Delete backup archive"
        message={
          pendingDelete
            ? `Delete ${pendingDelete}? It cannot be restored from this list afterwards.`
            : "Delete this backup archive?"
        }
        confirmLabel="Delete backup"
        onConfirm={async () => (pendingDelete ? deleteBackup(pendingDelete) : null)}
        onClose={() => setPendingDelete(null)}
      />
    </>
  );
}
