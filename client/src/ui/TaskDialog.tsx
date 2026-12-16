import { useEffect, useRef, useState } from "react";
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
import { isEditableTarget } from "../keyboard/editable";
import {
  formToTask,
  maskDateTimeInput,
  taskToForm,
  toLocalDateTime,
  type TaskFormState,
} from "../tasks/taskForm";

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

const ROWS = ["status", "importance", "effort", "due", "recurrence", "interval"] as const;

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

// Task attributes are replaced wholesale, unlike PATCH's merge semantics: this
// is what lets the form clear a due date or remove a recurrence rule.
//
// The dialog has a lightweight form-normal mode: j/k move rows, h/l adjust,
// H/L use larger steps, Enter focuses/edits, Ctrl+Enter saves, and gi converts
// the task to info. Native fields remain tabbable/clickable as a fallback.
export function TaskDialog({ open, note, onSave, onRemoveTask, onClose }: Props) {
  const [form, setForm] = useState<TaskFormState>(() => taskToForm(undefined));
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [activeRow, setActiveRow] = useState(0);
  const dueRef = useRef<HTMLInputElement | null>(null);
  const formRef = useRef<HTMLDivElement | null>(null);
  const gPending = useRef(false);
  const formNoteRef = useRef<string | null>(null);

  useEffect(() => {
    if (!open) {
      formNoteRef.current = null;
      return;
    }
    // Silent live refreshes replace the note object identity; only reset the
    // form when the dialog opens for a different note. External edits must not
    // wipe unsaved input.
    if (note && formNoteRef.current === note.id) return;
    if (!note && formNoteRef.current !== null) return; // note vanished while editing; keep draft
    setForm(taskToForm(note?.task));
    setError(null);
    setConfirming(false);
    setRemoving(false);
    setActiveRow(0);
    gPending.current = false;
    formNoteRef.current = note?.id ?? null;
    // Form normal mode owns the keyboard; fields remain reachable with Tab.
    window.setTimeout(() => formRef.current?.focus(), 0);
  }, [open, note?.id]);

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

  const shiftDue = (days: number, clear = false) => {
    if (clear) {
      update("due", "");
      return;
    }
    let base = form.due ? new Date(form.due) : new Date();
    if (Number.isNaN(base.getTime())) base = new Date();
    if (!form.due) base.setHours(9, 0, 0, 0);
    base.setDate(base.getDate() + days);
    update("due", toLocalDateTime(base.toISOString()));
  };

  const adjust = (delta: number, big = false) => {
    const row = ROWS[activeRow];
    switch (row) {
      case "status": {
        const index = STATUSES.indexOf(form.status as (typeof STATUSES)[number]);
        update("status", STATUSES[(index + Math.sign(delta) + STATUSES.length) % STATUSES.length]);
        break;
      }
      case "importance":
        update("importance", clamp(form.importance + Math.sign(delta), 1, 5));
        break;
      case "effort":
        update("effortMin", Math.max(0, form.effortMin + delta * (big ? 60 : 15)));
        break;
      case "due":
        shiftDue(delta * (big ? 7 : 1));
        break;
      case "recurrence": {
        const index = FREQUENCIES.findIndex((f) => f.value === form.frequency);
        const next = (index + Math.sign(delta) + FREQUENCIES.length) % FREQUENCIES.length;
        update("frequency", FREQUENCIES[next].value);
        break;
      }
      case "interval":
        update("interval", Math.max(1, form.interval + delta * (big ? 5 : 1)));
        break;
    }
  };

  const onFormKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.ctrlKey && event.key === "Enter") {
      event.preventDefault();
      submit();
      return;
    }
    if (confirming) return;
    // Native fields own their keys; Tab/click into a field must not be
    // intercepted by form-normal shortcuts.
    if (isEditableTarget(event.target)) return;

    if (event.key === "j" || event.key === "ArrowDown") {
      event.preventDefault();
      gPending.current = false;
      setActiveRow((row) => (row + 1) % ROWS.length);
    } else if (event.key === "k" || event.key === "ArrowUp") {
      event.preventDefault();
      gPending.current = false;
      setActiveRow((row) => (row - 1 + ROWS.length) % ROWS.length);
    } else if (event.key === "h" || event.key === "l") {
      event.preventDefault();
      adjust(event.key === "h" ? -1 : 1);
    } else if (event.key === "H" || event.key === "L") {
      event.preventDefault();
      adjust(event.key === "H" ? -1 : 1, true);
    } else if (event.key === "Enter" && ROWS[activeRow] === "due") {
      event.preventDefault();
      dueRef.current?.focus();
    } else if (ROWS[activeRow] === "due" && (event.key === "t" || event.key === "T" || event.key === "w" || event.key === "c")) {
      event.preventDefault();
      if (event.key === "t") shiftDue(0);
      else if (event.key === "T") shiftDue(1);
      else if (event.key === "w") shiftDue(7);
      else shiftDue(0, true);
    } else if (event.key === "g") {
      event.preventDefault();
      gPending.current = true;
    } else if (event.key === "i" && gPending.current) {
      event.preventDefault();
      gPending.current = false;
      setConfirming(true);
    } else {
      gPending.current = false;
    }
  };

  const rowSx = (index: number) => ({
    "& .MuiOutlinedInput-root": {
      borderColor: activeRow === index ? "primary.main" : undefined,
    },
  });

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs" data-testid="task-dialog">
      <DialogTitle sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
        Task — {note?.title ?? "note"}
      </DialogTitle>
      <DialogContent dividers>
        <Box
          ref={formRef}
          tabIndex={0}
          role="group"
          aria-label="Task attributes"
          onKeyDown={onFormKeyDown}
          sx={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr",
            gap: 2,
            pt: 0.5,
            outline: "none",
          }}
        >
          <TextField
            select
            size="small"
            label="status"
            value={form.status}
            onChange={(e) => update("status", e.target.value)}
            onFocus={() => setActiveRow(0)}
            sx={rowSx(0)}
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
            onFocus={() => setActiveRow(1)}
            sx={rowSx(1)}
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
            onFocus={() => setActiveRow(2)}
            sx={rowSx(2)}
            slotProps={{ htmlInput: { min: 0, "data-testid": "task-effort" } }}
          />
          <TextField
            inputRef={dueRef}
            size="small"
            label="due (YYYY-MM-DD HH:MM)"
            placeholder="YYYY-MM-DDTHH:MM"
            value={form.due}
            onChange={(e) => update("due", maskDateTimeInput(e.target.value))}
            onFocus={() => setActiveRow(3)}
            sx={rowSx(3)}
            slotProps={{
              inputLabel: { shrink: true },
              htmlInput: {
                "data-testid": "task-due",
                onFocus: (event: React.FocusEvent<HTMLInputElement>) => event.target.select(),
              },
            }}
          />
          <TextField
            select
            size="small"
            label="recurrence"
            value={form.frequency}
            onChange={(e) => update("frequency", e.target.value as TaskFormState["frequency"])}
            onFocus={() => setActiveRow(4)}
            sx={rowSx(4)}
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
            onFocus={() => setActiveRow(5)}
            sx={rowSx(5)}
            slotProps={{ htmlInput: { min: 1, "data-testid": "task-interval" } }}
          />
        </Box>
        <Typography variant="caption" color="text.disabled" sx={{ display: "block", mt: 1 }}>
          j/k row · h/l adjust · H/L large · Enter due · Ctrl+Enter save · gi convert
        </Typography>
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
