import { useEffect, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import FormControlLabel from "@mui/material/FormControlLabel";
import Radio from "@mui/material/Radio";
import RadioGroup from "@mui/material/RadioGroup";
import Typography from "@mui/material/Typography";
import { api } from "../api/client";
import type { ImportMode, ImportResult } from "../api/types";

interface Props {
  open: boolean;
  /** Called after a successful import so the graph snapshot reloads. */
  onImported: () => void;
  onClose: () => void;
}

function summary(result: ImportResult): string {
  const parts = [
    `${result.notes_created} created`,
    `${result.notes_updated} updated`,
    `${result.notes_skipped} skipped`,
  ];
  if (result.relations_added > 0) parts.push(`${result.relations_added} relations`);
  if (result.attachments_created > 0) parts.push(`${result.attachments_created} attachments`);
  if (result.attachments_skipped > 0) parts.push(`${result.attachments_skipped} attachments skipped`);
  if (result.blobs_written > 0) parts.push(`${result.blobs_written} blobs`);
  if (result.canvas_updated > 0) parts.push(`${result.canvas_updated} positions`);
  return parts.join(" · ");
}

// Portable import is deliberately explicit: the file and mode are visible,
// the result is a conflict report, and the graph is reloaded on success.
export function ImportDialog({ open, onImported, onClose }: Props) {
  const [mode, setMode] = useState<ImportMode>("merge");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    setMode("merge");
    setFile(null);
    setBusy(false);
    setError(null);
    setResult(null);
  }, [open]);

  const run = async () => {
    if (!file) return;
    setBusy(true);
    setError(null);
    setResult(null);
    try {
      const next = await api.importArchive(file, mode);
      setResult(next);
      onImported();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onClose={busy ? undefined : onClose} fullWidth maxWidth="sm" data-testid="import-dialog">
      <DialogTitle>Import portable archive</DialogTitle>
      <DialogContent dividers>
        <Typography variant="body2" color="text.secondary">
          Open a WorkOverlord <code>.zip</code> (Markdown bodies + attachments) or a
          <code> .json</code> export. JSON archives restore graph metadata; attachment
          bytes must already exist in this instance.
        </Typography>

        <Box sx={{ display: "flex", alignItems: "center", gap: 1, mt: 2 }}>
          <Button variant="outlined" onClick={() => inputRef.current?.click()} disabled={busy}>
            Choose file
          </Button>
          <Typography variant="body2" data-testid="import-filename" sx={{ minWidth: 0 }} noWrap>
            {file?.name ?? "no file selected"}
          </Typography>
          <input
            ref={inputRef}
            type="file"
            hidden
            accept=".zip,.json,application/zip,application/json"
            data-testid="import-file"
            onChange={(event) => {
              setFile(event.target.files?.[0] ?? null);
              setResult(null);
              setError(null);
            }}
          />
        </Box>

        <RadioGroup
          value={mode}
          onChange={(event) => setMode(event.target.value as ImportMode)}
          sx={{ mt: 2 }}
        >
          <FormControlLabel
            value="merge"
            disabled={busy}
            control={<Radio size="small" data-testid="import-mode-merge" />}
            label={
              <Box>
                <Typography variant="body2">Merge (safe)</Typography>
                <Typography variant="caption" color="text.secondary">
                  Keep existing notes and positions; add only what is missing.
                </Typography>
              </Box>
            }
          />
          <FormControlLabel
            value="overwrite"
            disabled={busy}
            control={<Radio size="small" data-testid="import-mode-overwrite" />}
            label={
              <Box>
                <Typography variant="body2">Overwrite</Typography>
                <Typography variant="caption" color="text.secondary">
                  Replace notes and canvas positions with the archive's version.
                </Typography>
              </Box>
            }
          />
        </RadioGroup>

        {error && (
          <Alert severity="error" sx={{ mt: 2 }} data-testid="import-error">
            {error}
          </Alert>
        )}
        {result && (
          <Alert severity="success" sx={{ mt: 2 }} data-testid="import-result">
            Imported: {summary(result)}
          </Alert>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={busy}>
          Close
        </Button>
        <Button
          variant="contained"
          onClick={() => void run()}
          disabled={!file || busy}
          data-testid="import-run"
        >
          {busy ? "Importing…" : "Import"}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
