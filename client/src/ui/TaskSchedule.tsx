import { useCallback, useEffect, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Typography from "@mui/material/Typography";
import { api } from "../api/client";
import type { Note, TaskInstance } from "../api/types";

interface Props {
  note: Note;
}

function instanceLabel(instance: TaskInstance): string {
  const due = new Date(instance.due_at).toLocaleString();
  return `${due} · ${instance.status}${instance.override ? " · override" : ""}`;
}

// Recurring task templates expose their materialized occurrences here. The
// section is self-contained because instances are mutable aggregates that are
// not part of the graph snapshot.
export function TaskSchedule({ note }: Props) {
  const [instances, setInstances] = useState<TaskInstance[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const recurrence = note.task?.recurrence;

  const load = useCallback(async () => {
    try {
      setInstances(await api.listInstances(note.id));
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [note.id]);

  useEffect(() => {
    void load();
  }, [load]);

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

  if (!recurrence && instances.length === 0) return null;

  return (
    <Box data-testid="task-schedule" sx={{ display: "flex", flexDirection: "column", gap: 0.75 }}>
      <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
        <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>
          SCHEDULE{recurrence ? ` · every ${recurrence.interval} ${recurrence.frequency}` : ""}
        </Typography>
        <Button
          size="small"
          disabled={busy}
          onClick={() => void act(() => api.materializeInstances(note.id))}
          data-testid="schedule-materialize"
        >
          Materialize
        </Button>
      </Box>
      {error && (
        <Alert severity="error" data-testid="schedule-error">
          {error}
        </Alert>
      )}
      {instances.length === 0 ? (
        <Typography variant="caption" color="text.disabled">
          no occurrences materialized
        </Typography>
      ) : (
        instances
          .slice(-6)
          .reverse()
          .map((instance) => {
            const terminal = instance.status === "done" || instance.status === "cancelled";
            return (
              <Box
                key={instance.id}
                data-testid="instance-row"
                sx={{ display: "flex", alignItems: "center", gap: 0.5 }}
              >
                <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>
                  {instanceLabel(instance)}
                </Typography>
                {!terminal && (
                  <>
                    <Button
                      size="small"
                      disabled={busy}
                      onClick={() =>
                        void act(() => api.completeInstance(instance.id))
                      }
                    >
                      Done
                    </Button>
                    <Button
                      size="small"
                      color="error"
                      disabled={busy}
                      onClick={() => void act(() => api.cancelInstance(instance.id))}
                    >
                      Cancel
                    </Button>
                  </>
                )}
              </Box>
            );
          })
      )}
    </Box>
  );
}
