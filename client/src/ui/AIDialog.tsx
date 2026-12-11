import { useEffect, useMemo, useRef, useState } from "react";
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
import type {
  AIContext,
  AIProposeResult,
  AIStatus,
  Note,
  PlanProposal,
  TaskProposal,
} from "../api/types";

interface Props {
  open: boolean;
  /** Pre-fills the goal prompt when the selection is a goal. */
  goal: Note | null;
  notes: Note[];
  onApplied: () => void;
  onClose: () => void;
}

function noteLabel(notes: Map<string, Note>, id: string): string {
  return notes.get(id)?.title ?? `${id.slice(0, 8)}…`;
}

function taskDelta(proposal: TaskProposal): string {
  const parts: string[] = [];
  if (proposal.status) parts.push(`status → ${proposal.status}`);
  if (proposal.importance !== undefined) parts.push(`importance → ${proposal.importance}`);
  if (proposal.effort_min !== undefined) parts.push(`effort → ${proposal.effort_min} min`);
  if (proposal.due_at) parts.push(`due → ${new Date(proposal.due_at).toLocaleString()}`);
  if (proposal.recurrence) {
    parts.push(`recurrence → ${proposal.recurrence.interval}× ${proposal.recurrence.frequency}`);
  }
  return parts.join(" · ") || "no visible delta";
}

export function AIDialog({ open, goal, notes, onApplied, onClose }: Props) {
  const [status, setStatus] = useState<AIStatus | null>(null);
  const [goalText, setGoalText] = useState("");
  const [proposals, setProposals] = useState<AIProposeResult | null>(null);
  const [context, setContext] = useState<AIContext | null>(null);
  const [loading, setLoading] = useState(false);
  const [generating, setGenerating] = useState(false);
  const [applying, setApplying] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [active, setActive] = useState(0);
  const [expandedKey, setExpandedKey] = useState<string | null>(null);
  const listRef = useRef<HTMLDivElement | null>(null);
  const rowRefs = useRef(new Map<string, HTMLElement>());

  const byID = useMemo(() => new Map(notes.map((note) => [note.id, note])), [notes]);

  useEffect(() => {
    if (!open) return;
    setGoalText(goal?.title ?? "");
    setProposals(null);
    setContext(null);
    setError(null);
    setNotice(null);
    setLoading(true);
    api
      .aiStatus()
      .then(setStatus)
      .catch((err) => setError(err instanceof Error ? err.message : String(err)))
      .finally(() => setLoading(false));
  }, [open, goal?.id]);

  const generate = async () => {
    setGenerating(true);
    setError(null);
    setNotice(null);
    try {
      setProposals(await api.aiProposals(goalText));
      setActive(0);
      setExpandedKey(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGenerating(false);
    }
  };

  const previewContext = async () => {
    if (!status?.tier) return;
    setError(null);
    try {
      setContext(await api.aiContext(status.tier));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const applyTask = async (proposal: TaskProposal) => {
    const key = `task:${proposal.note_id}:${proposal.id ?? ""}`;
    setApplying(key);
    setError(null);
    try {
      await api.applyTaskProposal(proposal);
      await onApplied();
      setProposals((prev) =>
        prev ? { ...prev, tasks: prev.tasks.filter((p) => p !== proposal) } : prev,
      );
      setNotice(`Applied task change to “${noteLabel(byID, proposal.note_id)}”.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setApplying(null);
    }
  };

  const applyPlan = async (proposal: PlanProposal) => {
    const key = `plan:${proposal.id ?? proposal.title}`;
    setApplying(key);
    setError(null);
    try {
      const note = await api.applyPlanProposal(proposal);
      await onApplied();
      setProposals((prev) =>
        prev ? { ...prev, plans: prev.plans.filter((p) => p !== proposal) } : prev,
      );
      setNotice(`Created “${note.title}”.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setApplying(null);
    }
  };

  const configured = status?.configured === true;

  const items = useMemo(() => {
    if (!proposals) return [];
    return [
      ...proposals.tasks.map((proposal, index) => ({
        key: `task:${proposal.note_id}:${proposal.id ?? index}`,
        kind: "task" as const,
        task: proposal,
        plan: undefined,
      })),
      ...proposals.plans.map((proposal, index) => ({
        key: `plan:${proposal.id ?? index}`,
        kind: "plan" as const,
        task: undefined,
        plan: proposal,
      })),
    ];
  }, [proposals]);

  useEffect(() => {
    if (items.length === 0) return;
    setActive((current) => Math.min(current, items.length - 1));
  }, [items.length]);

  useEffect(() => {
    if (!open || loading || generating || items.length === 0) return;
    listRef.current?.focus();
  }, [open, loading, generating, items.length]);

  useEffect(() => {
    const item = items[active];
    const row = item ? rowRefs.current.get(item.key) : null;
    const list = listRef.current;
    if (!row || !list) return;
    const r = row.getBoundingClientRect();
    const l = list.getBoundingClientRect();
    if (r.top < l.top) list.scrollTop -= l.top - r.top;
    else if (r.bottom > l.bottom) list.scrollTop += r.bottom - l.bottom;
  }, [active, items]);

  const applyItem = (item: (typeof items)[number] | undefined) => {
    if (!item || applying !== null) return;
    if (item.kind === "task" && item.task) void applyTask(item.task);
    else if (item.plan) void applyPlan(item.plan);
  };

  const onListKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (items.length === 0) return;
    if (event.key === "j" || event.key === "ArrowDown") {
      event.preventDefault();
      setActive((current) => (current + 1) % items.length);
      setExpandedKey(null);
    } else if (event.key === "k" || event.key === "ArrowUp") {
      event.preventDefault();
      setActive((current) => (current - 1 + items.length) % items.length);
      setExpandedKey(null);
    } else if (event.key === "g") {
      event.preventDefault();
      setActive(0);
      setExpandedKey(null);
    } else if (event.key === "G") {
      event.preventDefault();
      setActive(items.length - 1);
      setExpandedKey(null);
    } else if (event.key === "Enter") {
      event.preventDefault();
      const item = items[active];
      if (!item) return;
      if (expandedKey !== item.key) setExpandedKey(item.key);
      else applyItem(item);
    } else if (event.key === "Escape") {
      event.preventDefault();
      if (expandedKey) setExpandedKey(null);
      else onClose();
    }
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md" data-testid="ai-dialog">
      <DialogTitle>Ask AI for proposals</DialogTitle>
      <DialogContent dividers>
        {loading ? (
          <Box sx={{ display: "grid", placeItems: "center", py: 4 }}>
            <CircularProgress size={26} />
          </Box>
        ) : (
          <>
            <Box sx={{ display: "flex", alignItems: "center", gap: 1, mb: 2, flexWrap: "wrap" }}>
              <Typography variant="body2" color="text.secondary" sx={{ flex: 1 }}>
                {configured
                  ? `Provider: ${status?.provider} · ${status?.tier} context`
                  : "No AI provider configured"}
              </Typography>
              {configured && (
                <Button size="small" onClick={() => void previewContext()} data-testid="ai-context">
                  Preview context
                </Button>
              )}
            </Box>
            {!configured && (
              <Alert severity="info" sx={{ mb: 2 }}>
                Start with <code>AI_PROVIDER=ollama OLLAMA_MODEL=llama3.1</code> (local),
                or configure an OpenAI-compatible provider. Without a provider AI stays disabled.
              </Alert>
            )}
            <Box sx={{ display: "flex", gap: 1, alignItems: "flex-start" }}>
              <TextField
                size="small"
                fullWidth
                label="goal / instruction"
                value={goalText}
                onChange={(e) => setGoalText(e.target.value)}
                slotProps={{ htmlInput: { "data-testid": "ai-goal" } }}
              />
              <Button
                variant="contained"
                disabled={!configured || generating}
                onClick={() => void generate()}
                data-testid="ai-generate"
              >
                Generate
              </Button>
            </Box>
            {error && (
              <Alert severity="error" sx={{ mt: 2 }} data-testid="ai-error">
                {error}
              </Alert>
            )}
            {notice && (
              <Alert severity="success" sx={{ mt: 2 }} data-testid="ai-notice">
                {notice}
              </Alert>
            )}
            {context && (
              <Box sx={{ mt: 2 }} data-testid="ai-context-list">
                <Typography variant="caption" color="text.secondary">
                  Context for {context.tier} ({context.notes.length} notes)
                </Typography>
                <Box sx={{ display: "flex", flexDirection: "column", gap: 0.5, mt: 0.5 }}>
                  {context.notes.map((note) => (
                    <Box key={note.id} sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                      <Typography variant="body2" noWrap sx={{ flex: 1 }}>
                        {note.title}
                      </Typography>
                      <Chip size="small" variant="outlined" label={note.type} />
                      <Chip size="small" variant="outlined" label={note.privacy} />
                    </Box>
                  ))}
                </Box>
              </Box>
            )}
            {proposals && (
              <Box
                ref={listRef}
                tabIndex={0}
                role="listbox"
                aria-label="AI proposals"
                data-testid="ai-list"
                onKeyDown={onListKeyDown}
                sx={{ mt: 2, display: "flex", flexDirection: "column", gap: 1, outline: "none" }}
              >
                {proposals.tasks.length === 0 && proposals.plans.length === 0 && (
                  <Typography variant="body2" color="text.secondary" data-testid="ai-empty">
                    No proposals returned.
                  </Typography>
                )}
                {proposals.tasks.map((proposal, index) => {
                  const key = `task:${proposal.note_id}:${proposal.id ?? index}`;
                  const isActive = items[active]?.key === key;
                  const expanded = expandedKey === key;
                  return (
                    <Box
                      key={key}
                      ref={(el: HTMLElement | null) => {
                        if (el) rowRefs.current.set(key, el);
                        else rowRefs.current.delete(key);
                      }}
                      role="option"
                      aria-selected={isActive}
                      data-testid="ai-task-proposal"
                      onMouseEnter={() => setActive(items.findIndex((item) => item.key === key))}
                      sx={{
                        border: 1,
                        borderColor: isActive ? "primary.main" : "divider",
                        borderRadius: 1,
                        p: 1,
                      }}
                    >
                      <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                        <Typography variant="body2" sx={{ fontWeight: 600, flex: 1 }}>
                          Task · {noteLabel(byID, proposal.note_id)}
                        </Typography>
                        <Button
                          size="small"
                          disabled={applying !== null}
                          onClick={() => void applyTask(proposal)}
                          data-testid="ai-apply-task"
                        >
                          Apply
                        </Button>
                      </Box>
                      {expanded ? (
                        <>
                          <Typography variant="caption" color="text.secondary">
                            {taskDelta(proposal)}
                          </Typography>
                          {proposal.reason && (
                            <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>
                              {proposal.reason}
                            </Typography>
                          )}
                        </>
                      ) : (
                        <Typography variant="caption" color="text.disabled">
                          Enter for details
                        </Typography>
                      )}
                    </Box>
                  );
                })}
                {proposals.plans.map((proposal, index) => {
                  const key = `plan:${proposal.id ?? index}`;
                  const isActive = items[active]?.key === key;
                  const expanded = expandedKey === key;
                  return (
                    <Box
                      key={key}
                      ref={(el: HTMLElement | null) => {
                        if (el) rowRefs.current.set(key, el);
                        else rowRefs.current.delete(key);
                      }}
                      role="option"
                      aria-selected={isActive}
                      data-testid="ai-plan-proposal"
                      onMouseEnter={() => setActive(items.findIndex((item) => item.key === key))}
                      sx={{
                        border: 1,
                        borderColor: isActive ? "primary.main" : "divider",
                        borderRadius: 1,
                        p: 1,
                      }}
                    >
                      <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                        <Typography variant="body2" sx={{ fontWeight: 600, flex: 1 }}>
                          Plan · {proposal.title}
                        </Typography>
                        <Button
                          size="small"
                          disabled={applying !== null}
                          onClick={() => void applyPlan(proposal)}
                          data-testid="ai-apply-plan"
                        >
                          Apply
                        </Button>
                      </Box>
                      {expanded ? (
                        <Typography variant="caption" color="text.secondary">
                          {proposal.type ?? "info"}
                          {proposal.parent_id ? ` · under ${noteLabel(byID, proposal.parent_id)}` : ""}
                          {proposal.reason ? ` · ${proposal.reason}` : ""}
                        </Typography>
                      ) : (
                        <Typography variant="caption" color="text.disabled">
                          Enter for details
                        </Typography>
                      )}
                    </Box>
                  );
                })}
              </Box>
            )}
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
