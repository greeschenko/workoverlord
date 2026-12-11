import { useEffect, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import CircularProgress from "@mui/material/CircularProgress";
import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { api } from "../api/client";
import type { GoalNextResult, Note, NowResult } from "../api/types";
import { reasonLabel, scorePercent } from "../tasks/taskForm";

interface Props {
  open: boolean;
  /** When set, the dialog asks for that goal's next action instead of /now. */
  goal: Note | null;
  onPick: (noteID: string) => void;
  onClose: () => void;
}

type Projection = NowResult | GoalNextResult;

// Derived scheduler projection rendered as a review list. It never writes:
// choosing a candidate only selects the note on the map.
export function NowDialog({ open, goal, onPick, onClose }: Props) {
  const [result, setResult] = useState<Projection | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tags, setTags] = useState("");
  const [minutes, setMinutes] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);
  const [active, setActive] = useState(0);
  const listRef = useRef<HTMLDivElement | null>(null);
  const rowRefs = useRef(new Map<number, HTMLElement>());

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setLoading(true);
    setError(null);
    const contextTags = tags
      .split(",")
      .map((tag) => tag.trim().replace(/^#/, ""))
      .filter(Boolean);
    const availableMinutes = minutes.trim() === "" ? undefined : Number(minutes);
    const request = goal
      ? api.goalNext(goal.id, 20)
      : api.now({
          limit: 20,
          tags: contextTags,
          availableMinutes:
            availableMinutes !== undefined && Number.isFinite(availableMinutes)
              ? availableMinutes
              : undefined,
        });
    request
      .then((next) => {
        if (alive) {
          setResult(next);
          setActive(0);
        }
      })
      .catch((err) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
    // Tags/minutes are applied explicitly with Refresh.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, goal?.id, refreshKey]);

  const candidates = result?.candidates ?? [];

  // Once a result exists, the list owns the keyboard (filters stay reachable
  // with Tab). This is what makes W usable without a mouse.
  useEffect(() => {
    if (!open || loading || candidates.length === 0) return;
    listRef.current?.focus();
  }, [open, loading, candidates.length]);

  useEffect(() => {
    const row = rowRefs.current.get(active);
    const list = listRef.current;
    if (!row || !list) return;
    const r = row.getBoundingClientRect();
    const l = list.getBoundingClientRect();
    if (r.top < l.top) list.scrollTop -= l.top - r.top;
    else if (r.bottom > l.bottom) list.scrollTop += r.bottom - l.bottom;
  }, [active, candidates.length]);

  const move = (delta: number) => {
    if (candidates.length === 0) return;
    setActive((current) => (current + delta + candidates.length) % candidates.length);
  };

  const onListKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "j" || event.key === "ArrowDown") {
      event.preventDefault();
      move(1);
    } else if (event.key === "k" || event.key === "ArrowUp") {
      event.preventDefault();
      move(-1);
    } else if (event.key === "g") {
      event.preventDefault();
      setActive(0);
    } else if (event.key === "G") {
      event.preventDefault();
      setActive(Math.max(0, candidates.length - 1));
    } else if (event.key === "Enter") {
      event.preventDefault();
      const candidate = candidates[active];
      if (candidate) onPick(candidate.note.id);
    } else if (event.key === "Escape") {
      event.preventDefault();
      onClose();
    }
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm" data-testid="now-dialog">
      <DialogTitle>
        {goal ? `Next action — ${goal.title}` : "What should I do now?"}
      </DialogTitle>
      <DialogContent dividers>
        {!goal && (
          <Box sx={{ display: "flex", gap: 1, mb: 2, flexWrap: "wrap" }}>
            <TextField
              size="small"
              label="context tags"
              placeholder="work, home"
              value={tags}
              onChange={(e) => setTags(e.target.value)}
              slotProps={{ htmlInput: { "data-testid": "now-tags" } }}
              sx={{ flex: 1, minWidth: 160 }}
            />
            <TextField
              size="small"
              label="minutes available"
              type="number"
              value={minutes}
              onChange={(e) => setMinutes(e.target.value)}
              slotProps={{ htmlInput: { min: 0, "data-testid": "now-minutes" } }}
              sx={{ width: 150 }}
            />
            <Button onClick={() => setRefreshKey((key) => key + 1)} data-testid="now-refresh">
              Refresh
            </Button>
          </Box>
        )}
        {loading && (
          <Box sx={{ display: "grid", placeItems: "center", py: 4 }}>
            <CircularProgress size={26} />
          </Box>
        )}
        {error && <Alert severity="error">{error}</Alert>}
        {!loading && result && result.candidates.length === 0 && (
          <Typography variant="body2" color="text.secondary" data-testid="now-empty">
            No actionable tasks right now.
          </Typography>
        )}
        {!loading && result && result.candidates.length > 0 && (
          <Box
            ref={listRef}
            tabIndex={0}
            role="listbox"
            aria-label="Ranked tasks"
            onKeyDown={onListKeyDown}
            data-testid="now-list"
            sx={{ display: "flex", flexDirection: "column", gap: 0.75, outline: "none" }}
          >
            {result.candidates.map((candidate, index) => (
              <Box
                key={candidate.note.id}
                data-testid="now-candidate"
                role="option"
                aria-selected={index === active}
                ref={(el: HTMLElement | null) => {
                  if (el) rowRefs.current.set(index, el);
                  else rowRefs.current.delete(index);
                }}
                onMouseEnter={() => setActive(index)}
                onClick={() => onPick(candidate.note.id)}
                sx={{
                  display: "flex",
                  alignItems: "center",
                  gap: 1,
                  p: 1,
                  borderRadius: 1,
                  cursor: "pointer",
                  bgcolor: index === active ? "action.selected" : "transparent",
                  border: 1,
                  borderColor: index === active ? "primary.main" : "transparent",
                  "&:hover": { bgcolor: "action.hover" },
                }}
              >
                <Typography variant="caption" sx={{ width: 22, color: "text.disabled" }}>
                  {index + 1}
                </Typography>
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <Typography variant="body2" noWrap sx={{ fontWeight: index === active ? 700 : 500 }}>
                    {candidate.note.title}
                  </Typography>
                  <Box sx={{ display: "flex", gap: 0.5, flexWrap: "wrap", mt: 0.25 }}>
                    <Chip size="small" variant="outlined" label={candidate.note.type} />
                    {candidate.note.task && (
                      <Chip size="small" variant="outlined" label={candidate.note.task.status} />
                    )}
                    {candidate.reasons.slice(0, 3).map((reason) => (
                      <Chip
                        key={reason}
                        size="small"
                        color="secondary"
                        variant="outlined"
                        label={reasonLabel(reason)}
                      />
                    ))}
                  </Box>
                </Box>
                <Typography
                  variant="caption"
                  color="text.secondary"
                  sx={{ fontFamily: "monospace", minWidth: 42, textAlign: "right" }}
                >
                  {scorePercent(candidate.score.total)}
                </Typography>
              </Box>
            ))}
          </Box>
        )}
        {!loading && result && result.excluded.length > 0 && (
          <Box
            component="details"
            data-testid="now-excluded"
            sx={{ mt: 2, color: "text.secondary" }}
          >
            <Box component="summary" sx={{ cursor: "pointer", fontSize: 12 }}>
              Excluded ({result.excluded.length})
            </Box>
            <Box sx={{ display: "flex", flexDirection: "column", gap: 0.5, mt: 1 }}>
              {result.excluded.slice(0, 10).map((excluded) => (
                <Typography key={excluded.note.id} variant="caption">
                  {excluded.note.title} — {reasonLabel(excluded.reason)}
                </Typography>
              ))}
            </Box>
          </Box>
        )}
      </DialogContent>
    </Dialog>
  );
}
