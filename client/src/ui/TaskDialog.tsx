import { useEffect, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import MenuItem from "@mui/material/MenuItem";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import type { Note, TaskAttributes } from "../api/types";
import { formToTask, taskToForm, type TaskFormState } from "../tasks/taskForm";

interface Props {
  open: boolean;
  note: Note | null;
  onSave: (task: TaskAttributes) => void;
  /** Demote task → info; resolves to an error message or null on success. */
  onRemoveTask: () => Promise<string | null>;
  onClose: () => void;
}

const STATUSES = ["pending", "in_progress", "done", "cancelled"] as const;
const FREQUENCIES = [
  { value: "", label: "none" },
  { value: "daily", label: "daily" },
  { value: "weekly", label: "weekly" },
  { value: "monthly", label: "monthly" },
] as const;

// Task attributes are replaced wholesale, unlike PATCH's merge semantics: this
// is what lets the form clear a due date or remove a recurrence rule.
export function TaskDialog({ open, note, onSave, onRemoveTask, onClose }: Props) {
  const [form, setForm] = useState<TaskFormState>(() => taskToForm(undefined));
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [removing, setRemoving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setForm(taskToForm(note?.task));
    setError(null);
    setConfirming(false);
    setRemoving(false);
  }, [open, note?.id, note?.task]);

  const update = <K extends keyof TaskFormState>(key: K, value: TaskFormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const submit = () => {
    const result = formToTask(form);
    if (!result.task) {
      setError(result.error ?? "Invalid task attributes.");
      return;
    }
    setError(null);
    onSave(result.task);
    onClose();
  };

  const removeTaskType = async () => {
    setRemoving(true);
    const message = await onRemoveTask();
    setRemoving(false);
    if (message) {
      setError(message);
      return;
    }
    onClose();
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs" data-testid="task-dialog">
      <DialogTitle sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
        Task — {note?.title ?? "note"}
      </DialogTitle>
      <DialogContent dividers>
        <Box sx={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 2, pt: 0.5 }}>
          <TextField
            select
            size="small"
            label="status"
            value={form.status}
            onChange={(e) => update("status", e.target.value)}
            slotProps={{ htmlInput: { "data-testid": "task-status" } }}
          >
            {STATUSES.map((status) => (
              <MenuItem key={status} value={status}>
                {status}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            size="small"
            label="importance (1–5)"
            type="number"
            value={form.importance}
            onChange={(e) => update("importance", Number(e.target.value))}
            slotProps={{
              htmlInput: { min: 1, max: 5, "data-testid": "task-importance" },
            }}
          />
          <TextField
            size="small"
            label="effort (min)"
            type="number"
            value={form.effortMin}
            onChange={(e) => update("effortMin", Number(e.target.value))}
            slotProps={{ htmlInput: { min: 0, "data-testid": "task-effort" } }}
          />
          <TextField
            size="small"
            label="due"
            type="datetime-local"
            value={form.due}
            onChange={(e) => update("due", e.target.value)}
            slotProps={{
              inputLabel: { shrink: true },
              htmlInput: { "data-testid": "task-due" },
            }}
          />
          <TextField
            select
            size="small"
            label="recurrence"
            value={form.frequency}
            onChange={(e) => update("frequency", e.target.value as TaskFormState["frequency"])}
            slotProps={{ htmlInput: { "data-testid": "task-frequency" } }}
          >
            {FREQUENCIES.map((f) => (
              <MenuItem key={f.value} value={f.value}>
                {f.label}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            size="small"
            label="every N"
            type="number"
            disabled={form.frequency === ""}
            value={form.interval}
            onChange={(e) => update("interval", Number(e.target.value))}
            slotProps={{ htmlInput: { min: 1, "data-testid": "task-interval" } }}
          />
        </Box>
        {error && (
          <Alert severity="error" sx={{ mt: 2 }} data-testid="task-error">
            {error}
          </Alert>
        )}
      </DialogContent>
      <DialogActions sx={{ gap: 1 }}>
        {confirming ? (
          <>
            <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>
              Status, importance, effort, due and recurrence will be dropped. Relations stay.
            </Typography>
            <Button onClick={() => setConfirming(false)} disabled={removing}>
              Keep task
            </Button>
            <Button
              color="error"
              variant="contained"
              onClick={() => void removeTaskType()}
              disabled={removing}
              data-testid="task-demote-confirm"
            >
              Convert to info
            </Button>
          </>
        ) : (
          <>
            <Button
              color="error"
              onClick={() => setConfirming(true)}
              disabled={removing}
              data-testid="task-demote"
            >
              Convert to info
            </Button>
            <Box sx={{ flex: 1 }} />
            <Button onClick={onClose}>Cancel</Button>
            <Button variant="contained" onClick={submit} data-testid="task-save">
              Save
            </Button>
          </>
        )}
      </DialogActions>
    </Dialog>
  );
}
