import { useEffect, useMemo, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import CircularProgress from "@mui/material/CircularProgress";
import IconButton from "@mui/material/IconButton";
import TextField from "@mui/material/TextField";
import MenuItem from "@mui/material/MenuItem";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import AddIcon from "@mui/icons-material/Add";
import CloseIcon from "@mui/icons-material/Close";
import RefreshIcon from "@mui/icons-material/Refresh";
import SendIcon from "@mui/icons-material/Send";
import StopCircleIcon from "@mui/icons-material/StopCircle";
import { api } from "../api/client";
import type {
  ChatBootstrap,
  ChatContext,
  ChatEvent,
  ChatMapPoint,
  ChatMessage,
  ChatModelRef,
  ChatSession,
  ChatPermission,
  ChatTool,
} from "../api/types";
import { MarkdownBody } from "./MarkdownBody";

export interface ChatDraftContext {
  mapPoint: ChatMapPoint | null;
  noteIDs: string[];
}

export function emptyChatContext(): ChatDraftContext {
  return { mapPoint: null, noteIDs: [] };
}

interface Props {
  open: boolean;
  onClose: () => void;
  context: ChatDraftContext;
  onContextChange: (next: ChatDraftContext) => void;
  /** Current selected note ids (selection/subtree); Attach selection uses these. */
  selectedNoteIDs: string[];
  noteTitles: Map<string, string>;
}

interface ModelOption {
  key: string;
  ref: ChatModelRef;
  label: string;
}

function modelKey(ref?: ChatModelRef | null): string {
  if (!ref) return "";
  return `${ref.provider_id}/${ref.id}${ref.variant ? `#${ref.variant}` : ""}`;
}

function sessionLabel(session: ChatSession): string {
  const title = session.title?.trim() || "Chat";
  return `${title} · ${session.id.slice(0, 8)}`;
}

function ToolList({ tools }: { tools: ChatTool[] }) {
  if (tools.length === 0) return null;
  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 0.5, mt: 0.75 }} data-testid="chat-tools">
      {tools.map((tool) => (
        <Box
          key={tool.id}
          data-testid="chat-tool"
          sx={{
            display: "flex",
            alignItems: "center",
            gap: 1,
            px: 1,
            py: 0.5,
            borderRadius: 1,
            border: 1,
            borderColor: "divider",
            bgcolor: "background.default",
            fontSize: 12,
          }}
        >
          <Typography variant="caption" sx={{ fontFamily: "monospace", flex: 1 }} noWrap>
            {tool.name || "tool"}
          </Typography>
          <Chip
            size="small"
            label={tool.status}
            color={tool.status === "done" ? "success" : tool.status === "error" ? "error" : "warning"}
            sx={{ height: 18, fontSize: 10 }}
          />
        </Box>
      ))}
    </Box>
  );
}

function MessageView({ message }: { message: ChatMessage }) {
  const user = message.role === "user";
  return (
    <Box
      data-testid={user ? "chat-message-user" : "chat-message-assistant"}
      sx={{
        alignSelf: user ? "flex-end" : "flex-start",
        maxWidth: "92%",
        px: 1.5,
        py: 1,
        borderRadius: 1.5,
        bgcolor: user ? "primary.dark" : "action.hover",
        color: "text.primary",
        wordBreak: "break-word",
      }}
    >
      {user ? (
        <Typography variant="body2" sx={{ whiteSpace: "pre-wrap" }}>
          {message.text}
        </Typography>
      ) : (
        <MarkdownBody body={message.text} emptyText="(no text)" />
      )}
      {message.tools && message.tools.length > 0 && <ToolList tools={message.tools} />}
    </Box>
  );
}

// Right-hand chat panel backed by one persistent OpenCode session in a
// dedicated workspace. OpenCode handles the model/tool loop; WorkOverlord only
// proxies messages/events and keeps the workspace configured for its MCP tools.
export function ChatPanel({
  open,
  onClose,
  context,
  onContextChange,
  selectedNoteIDs,
  noteTitles,
}: Props) {
  const [bootstrap, setBootstrap] = useState<ChatBootstrap | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [model, setModel] = useState<ChatModelRef | null>(null);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const [streamText, setStreamText] = useState("");
  const [streamTools, setStreamTools] = useState<ChatTool[]>([]);
  const [permission, setPermission] = useState<ChatPermission | null>(null);
  const [addingIDs, setAddingIDs] = useState(false);
  const [idsInput, setIDsInput] = useState("");
  const streamTextRef = useRef("");
  const streamToolsRef = useRef<ChatTool[]>([]);
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const mountedRef = useRef(true);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await api.chatBootstrap();
      if (!mountedRef.current) return;
      setBootstrap(data);
      setMessages(data.messages ?? []);
      setModel(data.model ?? data.session?.model ?? null);
      setPermission(null);
      setStreamText("");
      setStreamTools([]);
      streamTextRef.current = "";
      streamToolsRef.current = [];
    } catch (err) {
      if (mountedRef.current) setError(err instanceof Error ? err.message : String(err));
    } finally {
      if (mountedRef.current) setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) {
      abortRef.current?.abort();
      abortRef.current = null;
      return;
    }
    setBootstrap(null);
    setMessages([]);
    setInput("");
    setSending(false);
    setError(null);
    setAddingIDs(false);
    setIDsInput("");
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages, streamText, streamTools, sending]);

  const options = useMemo<ModelOption[]>(() => {
    const out: ModelOption[] = [];
    const seen = new Set<string>();
    for (const m of bootstrap?.models ?? []) {
      const base: ChatModelRef = { id: m.id, provider_id: m.provider_id };
      const key = modelKey(base);
      if (!seen.has(key)) {
        seen.add(key);
        out.push({ key, ref: base, label: `${m.name} (${m.provider_id})` });
      }
      for (const variant of m.variants ?? []) {
        const ref: ChatModelRef = { ...base, variant };
        const vkey = modelKey(ref);
        if (!seen.has(vkey)) {
          seen.add(vkey);
          out.push({ key: vkey, ref, label: `${m.name} · ${variant}` });
        }
      }
    }
    if (model && !seen.has(modelKey(model))) {
      out.unshift({ key: modelKey(model), ref: model, label: `${model.provider_id}/${model.id}` });
    }
    return out;
  }, [bootstrap, model]);

  const changeModel = async (key: string) => {
    const option = options.find((o) => o.key === key);
    if (!option) return;
    setError(null);
    try {
      const res = await api.chatSetModel(option.ref);
      setModel(res.model);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const sendText = async (raw: string, clearInput: boolean) => {
    const text = raw.trim();
    if (!text || sending || !bootstrap?.status.available) return;
    if (clearInput) setInput("");
    setError(null);
    setPermission(null);
    setSending(true);
    setMessages((prev) => [...prev, { id: `user-${Date.now()}`, role: "user", text }]);
    streamTextRef.current = "";
    streamToolsRef.current = [];
    setStreamText("");
    setStreamTools([]);
    const payload: ChatContext = {};
    if (context.mapPoint) payload.map_point = context.mapPoint;
    if (context.noteIDs.length > 0) payload.note_ids = context.noteIDs;
    onContextChange(emptyChatContext());
    const controller = new AbortController();
    abortRef.current = controller;
    try {
      await api.chatStream(text, payload, (event: ChatEvent) => {
        if (!mountedRef.current) return;
        if (event.type === "delta" && event.text) {
          streamTextRef.current += event.text;
          setStreamText(streamTextRef.current);
        } else if (event.type === "tool" && event.tool) {
          const next = [...streamToolsRef.current];
          const idx = next.findIndex((t) => t.id === event.tool!.id);
          if (idx >= 0) next[idx] = event.tool;
          else next.push(event.tool);
          streamToolsRef.current = next;
          setStreamTools(next);
        } else if (event.type === "permission" && event.permission) {
          setPermission(event.permission);
        } else if (event.type === "error") {
          setError(event.error || "Chat error");
        }
      }, controller.signal);
    } catch (err) {
      if (mountedRef.current && !controller.signal.aborted) {
        setError(err instanceof Error ? err.message : String(err));
      }
    } finally {
      if (abortRef.current === controller) abortRef.current = null;
      if (mountedRef.current && !controller.signal.aborted) {
        const finalText = streamTextRef.current;
        const finalTools = streamToolsRef.current;
        if (finalText || finalTools.length > 0) {
          setMessages((prev) => [
            ...prev,
            { id: `assistant-${Date.now()}`, role: "assistant", text: finalText, tools: finalTools },
          ]);
        }
        setSending(false);
        setStreamText("");
        setStreamTools([]);
        streamTextRef.current = "";
        streamToolsRef.current = [];
      }
    }
  };

  const send = () => {
    void sendText(input, true);
  };

  const lastUser = useMemo(
    () => [...messages].reverse().find((message) => message.role === "user") ?? null,
    [messages],
  );

  const stats = useMemo(() => {
    const texts = messages.map((message) => message.text);
    if (sending && streamText) texts.push(streamText);
    const chars = texts.reduce((sum, text) => sum + text.length, 0);
    return {
      messages: messages.length + (sending ? 1 : 0),
      tokens: Math.ceil(chars / 4),
    };
  }, [messages, sending, streamText]);

  const sessions = useMemo<ChatSession[]>(() => {
    if (bootstrap?.sessions && bootstrap.sessions.length > 0) return bootstrap.sessions;
    return bootstrap?.session ? [bootstrap.session] : [];
  }, [bootstrap]);

  const switchSession = async (id: string) => {
    if (!id || id === bootstrap?.session?.id || sending) return;
    setError(null);
    try {
      await api.chatSelectSession(id);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const newSession = async () => {
    if (sending) return;
    setError(null);
    try {
      await api.chatNewSession();
      setInput("");
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const stop = async () => {
    try {
      await api.chatStop();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const replyPermission = async (decision: "once" | "always" | "reject") => {
    if (!permission) return;
    setError(null);
    try {
      await api.chatReplyPermission(permission.id, decision);
      setPermission(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const attachSelection = () => {
    if (selectedNoteIDs.length === 0) return;
    const next = [...context.noteIDs];
    for (const id of selectedNoteIDs) {
      if (!next.includes(id)) next.push(id);
    }
    onContextChange({ ...context, noteIDs: next });
  };

  const addIDs = () => {
    const ids = idsInput
      .split(/[\s,]+/)
      .map((id) => id.trim())
      .filter(Boolean);
    if (ids.length === 0) return;
    const next = [...context.noteIDs];
    for (const id of ids) {
      if (!next.includes(id)) next.push(id);
    }
    onContextChange({ ...context, noteIDs: next });
    setIDsInput("");
    setAddingIDs(false);
  };

  const removeNote = (id: string) => {
    onContextChange({ ...context, noteIDs: context.noteIDs.filter((noteID) => noteID !== id) });
  };

  if (!open) return null;

  const available = bootstrap?.status.available === true;

  return (
    <Box
      component="aside"
      data-testid="chat-panel"
      sx={{
        position: "absolute",
        top: 0,
        right: 0,
        bottom: 0,
        width: 390,
        maxWidth: "92vw",
        zIndex: 20,
        borderLeft: 1,
        borderColor: "divider",
        bgcolor: "background.paper",
        display: "flex",
        flexDirection: "column",
      }}
    >
      <Box sx={{ display: "flex", alignItems: "center", gap: 1, px: 1.5, py: 1, borderBottom: 1, borderColor: "divider" }}>
        <Typography variant="subtitle2" sx={{ flex: 1 }}>
          Chat — WorkOverlord
        </Typography>
        <Tooltip title="Close chat">
          <IconButton size="small" onClick={onClose} aria-label="close chat" data-testid="chat-close">
            <CloseIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      </Box>

      {loading && (
        <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 1 }} data-testid="chat-loading">
          <CircularProgress size={16} />
          <Typography variant="caption" color="text.secondary">
            Starting OpenCode session…
          </Typography>
        </Box>
      )}

      {!loading && bootstrap && !available && (
        <Alert severity="info" sx={{ m: 1.5 }} data-testid="chat-unavailable">
          <Typography variant="body2" sx={{ fontWeight: 600 }}>
            Chat unavailable
          </Typography>
          <Typography variant="body2">{bootstrap.status.reason || "OpenCode CLI is not available."}</Typography>
          <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.5 }}>
            Install OpenCode CLI and make sure `opencode` is in PATH, then reopen chat.
          </Typography>
        </Alert>
      )}

      {!loading && bootstrap && available && (
        <>
          <Box sx={{ display: "flex", alignItems: "center", gap: 1, px: 1.5, py: 1, borderBottom: 1, borderColor: "divider" }}>
            <TextField
              select
              size="small"
              label="Session"
              value={bootstrap.session?.id ?? ""}
              onChange={(event) => void switchSession(event.target.value)}
              disabled={sending || loading}
              sx={{ flex: 1, minWidth: 0 }}
              slotProps={{ htmlInput: { "data-testid": "chat-session" } }}
            >
              {sessions.map((session) => (
                <MenuItem key={session.id} value={session.id}>
                  {sessionLabel(session)}
                </MenuItem>
              ))}
            </TextField>
            <Tooltip title="New chat">
              <span>
                <IconButton
                  size="small"
                  aria-label="new chat"
                  onClick={() => void newSession()}
                  disabled={sending || loading}
                  data-testid="chat-new-session"
                >
                  <AddIcon fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
          </Box>
          <Box sx={{ display: "flex", alignItems: "center", gap: 1, px: 1.5, py: 1, borderBottom: 1, borderColor: "divider" }}>
            <TextField
              select
              size="small"
              label="Model"
              value={model ? modelKey(model) : ""}
              onChange={(event) => void changeModel(event.target.value)}
              disabled={sending}
              sx={{ flex: 1, minWidth: 0 }}
              slotProps={{ htmlInput: { "data-testid": "chat-model" } }}
            >
              {options.map((option) => (
                <MenuItem key={option.key} value={option.key}>
                  {option.label}
                </MenuItem>
              ))}
            </TextField>
            <Tooltip title="Approximate from loaded message text (characters / 4)">
              <Chip
                size="small"
                data-testid="chat-stats"
                label={`${stats.messages} msgs · ~${stats.tokens} tok`}
                sx={{ fontFamily: "monospace", flexShrink: 0 }}
              />
            </Tooltip>
            <Tooltip title="Reload session">
              <span>
                <IconButton size="small" onClick={() => void load()} disabled={loading || sending}>
                  <span style={{ fontSize: 14 }}>↻</span>
                </IconButton>
              </span>
            </Tooltip>
          </Box>

          <Box
            ref={scrollRef}
            data-testid="chat-messages"
            sx={{ flex: 1, minHeight: 0, overflowY: "auto", p: 1.5, display: "flex", flexDirection: "column", gap: 1.25 }}
          >
            {messages.length === 0 && !sending && (
              <Typography variant="body2" color="text.secondary">
                Ask anything about your WorkOverlord map, or ask the agent to create, edit, relate or move notes.
              </Typography>
            )}
            {messages.map((message) => (
              <MessageView key={message.id} message={message} />
            ))}
            {sending && (
              <Box
                data-testid="chat-streaming"
                sx={{
                  alignSelf: "flex-start",
                  maxWidth: "92%",
                  px: 1.5,
                  py: 1,
                  borderRadius: 1.5,
                  bgcolor: "action.hover",
                  color: "text.primary",
                }}
              >
                {streamText ? (
                  <MarkdownBody body={streamText} />
                ) : (
                  <Typography variant="caption" color="text.secondary">
                    Thinking…
                  </Typography>
                )}
                <ToolList tools={streamTools} />
              </Box>
            )}
          </Box>

          {available && (
            <Box
              data-testid="chat-context"
              sx={{
                px: 1.5,
                py: 1,
                borderTop: 1,
                borderColor: "divider",
                display: "flex",
                flexWrap: "wrap",
                alignItems: "center",
                gap: 0.75,
              }}
            >
              {context.mapPoint && (
                <Chip
                  size="small"
                  data-testid="chat-context-point"
                  label={`📍 Map point (${context.mapPoint.x.toFixed(2)}, ${context.mapPoint.y.toFixed(2)})`}
                  onDelete={() => onContextChange({ ...context, mapPoint: null })}
                  sx={{ fontFamily: "monospace" }}
                />
              )}
              {context.noteIDs.map((id) => (
                <Chip
                  key={id}
                  size="small"
                  data-testid="chat-context-note"
                  title={`Note id: ${id}`}
                  label={`Note: ${noteTitles.get(id) ?? id}`}
                  onDelete={() => removeNote(id)}
                  sx={{ maxWidth: 320 }}
                />
              ))}
              <Button
                size="small"
                variant="outlined"
                onClick={attachSelection}
                disabled={sending || selectedNoteIDs.length === 0}
                data-testid="chat-attach-selection"
              >
                Attach selection
              </Button>
              <Button
                size="small"
                variant="outlined"
                onClick={() => setAddingIDs((v) => !v)}
                disabled={sending}
                data-testid="chat-add-ids"
              >
                Add IDs…
              </Button>
              {addingIDs && (
                <Box sx={{ display: "flex", alignItems: "center", gap: 0.75, width: "100%" }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder="note ids (comma, space or newline separated)"
                    value={idsInput}
                    onChange={(event) => setIDsInput(event.target.value)}
                    onKeyDown={(event) => {
                      if (event.key === "Enter") {
                        event.preventDefault();
                        addIDs();
                      }
                    }}
                    slotProps={{ htmlInput: { "data-testid": "chat-ids-input" } }}
                  />
                  <Button size="small" variant="contained" onClick={addIDs} data-testid="chat-ids-add">
                    Add
                  </Button>
                </Box>
              )}
            </Box>
          )}

          {permission && (
            <Alert
              severity="warning"
              sx={{ mx: 1.5, mb: 1 }}
              data-testid="chat-permission"
              action={
                <Box sx={{ display: "flex", gap: 0.5 }}>
                  <Button size="small" color="inherit" onClick={() => void replyPermission("once")} data-testid="chat-permission-allow">
                    Allow
                  </Button>
                  <Button size="small" color="inherit" onClick={() => void replyPermission("always")} data-testid="chat-permission-always">
                    Always
                  </Button>
                  <Button size="small" color="inherit" onClick={() => void replyPermission("reject")} data-testid="chat-permission-reject">
                    Reject
                  </Button>
                </Box>
              }
            >
              <Typography variant="caption" sx={{ display: "block" }}>
                Permission requested: {permission.action}
                {permission.resources?.length ? ` — ${permission.resources.join(", ")}` : ""}
              </Typography>
            </Alert>
          )}

          {error && (
            <Alert severity="error" sx={{ mx: 1.5, mb: 1 }} onClose={() => setError(null)} data-testid="chat-error">
              {error}
            </Alert>
          )}

          <Box sx={{ display: "flex", alignItems: "flex-end", gap: 1, p: 1.5, borderTop: 1, borderColor: "divider" }}>
            <TextField
              multiline
              minRows={1}
              maxRows={5}
              size="small"
              fullWidth
              placeholder="Message the WorkOverlord agent…"
              value={input}
              onChange={(event) => setInput(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                  event.preventDefault();
                  send();
                }
              }}
              disabled={sending}
              slotProps={{ htmlInput: { "data-testid": "chat-input" } }}
            />
            {sending ? (
              <Button
                variant="outlined"
                color="warning"
                startIcon={<StopCircleIcon />}
                onClick={() => void stop()}
                data-testid="chat-stop"
              >
                Stop
              </Button>
            ) : (
              <>
                {lastUser && (
                  <Button
                    variant="outlined"
                    startIcon={<RefreshIcon />}
                    onClick={() => void sendText(lastUser.text, false)}
                    data-testid="chat-retry"
                  >
                    Retry
                  </Button>
                )}
                <Button
                  variant="contained"
                  startIcon={<SendIcon />}
                  onClick={send}
                  disabled={!input.trim()}
                  data-testid="chat-send"
                >
                  Send
                </Button>
              </>
            )}
          </Box>
        </>
      )}
    </Box>
  );
}
