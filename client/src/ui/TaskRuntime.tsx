import { useCallback, useEffect, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Typography from "@mui/material/Typography";
import { api } from "../api/client";
import type { Execution, Note } from "../api/types";
import { elapsedMinutes, formatElapsed } from "../tasks/taskForm";

interface Props {
  note: Note;
  /** Bumped by global keyboard actions so the section refetches history. */
  refreshKey?: number;
}

// Execution history is note-level and mutable, so this section owns its own
// fetch/refresh instead of waiting for a graph snapshot reload.
export function TaskRuntime({ note, refreshKey = 0 }: Props) {
  const [executions, setExecutions] = useState<Execution[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const load = useCallback(async () => {
    try {
      setExecutions(await api.listExecutions(note.id));
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [note.id]);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  const open = executions.find((ex) => ex.status === "open") ?? null;
  useEffect(() => {
    if (!open) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [open?.id]);

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await fn();
      await load();
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const finish = (status: "done" | "deferred" | "cancelled") => {
    if (!open) return;
    const minutes = elapsedMinutes(open.started_at, nowMs);
    void act(() => api.endExecution(note.id, status, minutes));
  };

  return (
    <Box data-testid="task-runtime" sx={{ display: "flex", flexDirection: "column", gap: 1 }}>
      <Box sx={{ display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
        <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>
          SESSION
        </Typography>
        {open ? (
          <>
            <Chip
              size="small"
              color="primary"
              label={formatElapsed(open.started_at, nowMs)}
              data-testid="execution-elapsed"
            />
            <Button size="small" disabled={busy} onClick={() => finish("done")} data-testid="execution-done">
              Done
            </Button>
            <Button size="small" disabled={busy} onClick={() => finish("deferred")}>
              Defer
            </Button>
            <Button size="small" color="error" disabled={busy} onClick={() => finish("cancelled")}>
              Cancel
            </Button>
          </>
        ) : (
          <Button
            size="small"
            variant="outlined"
            disabled={busy}
            onClick={() => void act(() => api.startExecution(note.id))}
            data-testid="execution-start"
          >
            Start session
          </Button>
        )}
      </Box>
      {error && (
        <Alert severity="error" data-testid="execution-error">
          {error}
        </Alert>
      )}
      {executions.length > 0 && (
        <Box sx={{ display: "flex", flexDirection: "column", gap: 0.5 }}>
          {executions
            .slice(-3)
            .reverse()
            .map((ex) => (
              <Box
                key={ex.id}
                data-testid="execution-row"
                sx={{ display: "flex", alignItems: "center", gap: 1, fontSize: 12 }}
              >
                <Typography variant="caption" sx={{ minWidth: 64 }}>
                  {ex.status}
                </Typography>
                <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>
                  {ex.effort_min ? `${ex.effort_min} min` : "—"} ·{" "}
                  {new Date(ex.started_at).toLocaleString()}
                </Typography>
                {ex.status === "deferred" && (
                  <Button
                    size="small"
                    disabled={busy}
                    onClick={() => void act(() => api.reopenExecution(ex.id))}
                  >
                    Reopen
                  </Button>
                )}
              </Box>
            ))}
        </Box>
      )}
    </Box>
  );
}
