import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import CircularProgress from "@mui/material/CircularProgress";
import LinearProgress from "@mui/material/LinearProgress";
import Snackbar from "@mui/material/Snackbar";
import { api } from "./api/client";
import type { BackupStatus, GraphSnapshot, Note, Reminder, TaskAttributes } from "./api/types";
import { filesFromClipboard } from "./attachments/paste";
import { copyText } from "./clipboard";
import { CanvasView } from "./canvas/CanvasView";
import type { CommandContext } from "./commands/registry";
import { descendantNoteIDs, movePlan, noteNodeKey, siblingParents } from "./editing/plans";
import { isEditableTarget } from "./keyboard/editable";
import { useVimKeyboard } from "./keyboard/useVimKeyboard";
import { arrangeLayout, arrangeSubtreeLayout, fallbackLayout, placeNear } from "./layout/layout";
import {
  fitViewport,
  identityViewport,
  panBy,
  screenToWorld,
  zoomAt,
  type Vec,
  type Viewport,
} from "./canvas/viewport";
import { centerOn } from "./keyboard/navigate";
import {
  attachmentRef,
  buildIndex,
  nodeKey,
  parseNodeKey,
  type GraphIndex,
  type NodeRef,
} from "./model/graph";
import { notesUsingAttachment } from "./model/links";
import { renderMarkdownText } from "./markdown/markdown";
import { buildDetailTree } from "./details/tree";
import { selectionRoots, subtreeKeys, subtreeWithAttachments } from "./model/selection";
import { AppToolbar } from "./ui/AppToolbar";
import { BackupManagerDialog } from "./ui/BackupManagerDialog";
import { CommandBar } from "./ui/CommandBar";
import { ConfirmDialog } from "./ui/ConfirmDialog";
import { HelpDialog } from "./ui/HelpDialog";
import { DrawingDialog } from "./ui/DrawingDialog";
import { ChatPanel, emptyChatContext, type ChatDraftContext } from "./ui/ChatPanel";
import { DetailChildren } from "./ui/DetailChildren";
import { ImportDialog } from "./ui/ImportDialog";
import { LinkDialog } from "./ui/LinkDialog";
import { Lightbox } from "./ui/Lightbox";
import type { PickerItem } from "./ui/ListPicker";
import { MarkdownPreviewDialog } from "./ui/MarkdownPreviewDialog";
import { MoveDialog } from "./ui/MoveDialog";
import { NowDialog } from "./ui/NowDialog";
import { PropertiesDialog } from "./ui/PropertiesDialog";
import { RelateDialog, type RelatableKind } from "./ui/RelateDialog";
import { RemindersDialog, type ReminderPermission } from "./ui/RemindersDialog";
import { RenameBar } from "./ui/RenameBar";
import { SearchBar } from "./ui/SearchBar";
import { StatusBar } from "./ui/StatusBar";
import { TagsBar } from "./ui/TagsBar";
import { TaskDialog } from "./ui/TaskDialog";
import { TrashDialog } from "./ui/TrashDialog";
import { WikiLinkPickerDialog } from "./ui/WikiLinkPickerDialog";
import { allTags as collectTags } from "./model/tags";
import { resolveWikiTarget } from "./wiki/resolve";
import { elapsedMinutes } from "./tasks/taskForm";
import {
  loadReminderState,
  reminderNotification,
  reminderStateEqual,
  reminderTick,
  saveReminderState,
  snoozeReminder,
  visibleReminders,
  type ReminderState,
} from "./reminders/state";

// CodeMirror only loads when the body editor opens, keeping the initial
// bundle small.
const BodyEditorDialog = lazy(() =>
  import("./ui/BodyEditorDialog").then((m) => ({ default: m.BodyEditorDialog })),
);

interface UndoEntry {
  label: string;
  undo: () => Promise<void>;
}

// Width of the chat overlay; the camera centres in the visible area when it
// is open. Detail pseudo-children live on the map itself and reserve no space.
const CHAT_WIDTH = 390;

function indexHasNode(index: GraphIndex, key: string): boolean {
  const ref = parseNodeKey(key);
  return ref.kind === "note" ? index.notes.has(ref.id) : index.attachments.has(ref.id);
}

function noteIDFromKey(key: string | null): string | null {
  if (!key) return null;
  const ref = parseNodeKey(key);
  return ref.kind === "note" ? ref.id : null;
}

export default function App() {
  const [snapshot, setSnapshot] = useState<GraphSnapshot | null>(null);
  const [positions, setPositions] = useState<Map<string, Vec>>(new Map());
  const [pinned, setPinned] = useState<Set<string>>(new Set());
  const [selected, setSelected] = useState<string | null>(null);
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set());
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [syncState, setSyncState] = useState<"live" | "syncing" | "offline">("offline");
  const snapshotSeq = useRef(0);
  const syncOnlineRef = useRef(false);
  const [rename, setRename] = useState<{ id: string; value: string } | null>(null);
  const [move, setMove] = useState<{ ids: string[]; parents: Record<string, string[]> } | null>(null);
  const [bodyEdit, setBodyEdit] = useState<{ id: string } | null>(null);
  const undoRef = useRef<UndoEntry[]>([]);
  const executionChain = useRef<Promise<void>>(Promise.resolve());
  const [undoDepth, setUndoDepth] = useState(0);
  const [commandOpen, setCommandOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const searchOriginRef = useRef<string | null>(null);
  const lastSearchRef = useRef<{ keys: string[]; index: number }>({ keys: [], index: -1 });
  const [tagsEdit, setTagsEdit] = useState<{ id: string; tags: string[] } | null>(null);
  const [previewID, setPreviewID] = useState<string | null>(null);
  const [relate, setRelate] = useState<{ sourceID: string; kind: RelatableKind | null } | null>(null);
  const [viewport, setViewport] = useState<Viewport>(identityViewport);
  const [canvasSize, setCanvasSize] = useState({ w: 0, h: 0 });
  const [helpOpen, setHelpOpen] = useState(false);
  const [propertiesFor, setPropertiesFor] = useState<string | null>(null);
  const [bodyPreviewFor, setBodyPreviewFor] = useState<string | null>(null);
  const [taskEditFor, setTaskEditFor] = useState<string | null>(null);
  const [nowOpen, setNowOpen] = useState(false);
  const [nowGoalID, setNowGoalID] = useState<string | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatContext, setChatContext] = useState<ChatDraftContext>(emptyChatContext);
  const [linkForNote, setLinkForNote] = useState<string | null>(null);
  const [drawingFor, setDrawingFor] = useState<{ noteID: string; attachmentID?: string } | null>(null);
  const [confirmConvertFor, setConfirmConvertFor] = useState<string | null>(null);
  const [confirmDeleteSelection, setConfirmDeleteSelection] = useState<{
    notes: string[];
    attachments: string[];
    shared: number;
  } | null>(null);
  const [executionVersion, setExecutionVersion] = useState(0);
  const [syncVersion, setSyncVersion] = useState(0);
  const [copyNotice, setCopyNotice] = useState<string | null>(null);
  const [trashOpen, setTrashOpen] = useState(false);
  const [backupsOpen, setBackupsOpen] = useState(false);
  const [backupStatus, setBackupStatus] = useState<BackupStatus | null>(null);
  const [wikiPicker, setWikiPicker] = useState<{ target: string; matches: Note[] } | null>(null);
  const [reminders, setReminders] = useState<Reminder[]>([]);
  const [remindersLoaded, setRemindersLoaded] = useState(false);
  const [remindersOpen, setRemindersOpen] = useState(false);
  const [reminderState, setReminderState] = useState<ReminderState>(() => loadReminderState());
  const reminderStateRef = useRef<ReminderState>(reminderState);
  const [reminderPermission, setReminderPermission] = useState<ReminderPermission>(() =>
    typeof Notification === "undefined" ? "unsupported" : Notification.permission,
  );

  const applySnapshot = useCallback((snap: GraphSnapshot) => {
    const nextIndex = buildIndex(snap);
    setPositions((prev) => {
      // Keep what is already on screen (manual drags, fallbacks for nodes
      // without a stored position); server positions overlay local ones.
      const stored = new Map(prev);
      for (const [key, pos] of nextIndex.stored) stored.set(key, pos);
      return fallbackLayout({ nodes: nextIndex.nodes, edges: nextIndex.edges, stored });
    });
    setPinned(new Set(nextIndex.storedPinned));
    setSnapshot(snap);
    setSyncVersion((version) => version + 1);
  }, []);

  const fetchSnapshot = useCallback(
    async (silent: boolean) => {
      const seq = ++snapshotSeq.current;
      if (!silent) setLoading(true);
      try {
        const snap = await api.snapshot();
        if (seq !== snapshotSeq.current) return;
        applySnapshot(snap);
        if (!silent) setError(null);
      } catch (err) {
        if (!silent) setError(err instanceof Error ? err.message : String(err));
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [applySnapshot],
  );

  const load = useCallback(() => fetchSnapshot(false), [fetchSnapshot]);
  const refreshSnapshot = useCallback(() => fetchSnapshot(true), [fetchSnapshot]);

  useEffect(() => {
    void load();
  }, [load]);

  // Automatic-backup status is independent of the graph snapshot; refresh it
  // once immediately and then periodically for the Backup tooltip.
  const refreshBackupStatus = useCallback(async () => {
    try {
      setBackupStatus(await api.backupStatus());
    } catch {
      // Status is informational; keep the toolbar usable when unavailable.
    }
  }, []);
  useEffect(() => {
    void refreshBackupStatus();
    const timer = window.setInterval(() => {
      void refreshBackupStatus();
    }, 60_000);
    return () => window.clearInterval(timer);
  }, [refreshBackupStatus]);

  // Reminders are a derived projection of task due dates. Refresh on a timer
  // (an approaching deadline changes without a graph write) and whenever the
  // graph snapshot changes (SSE graph.changed → etag refresh).
  const refreshReminders = useCallback(async () => {
    try {
      const res = await api.reminders();
      setReminders(res.reminders);
      setRemindersLoaded(true);
    } catch {
      // Reminders are informational; keep the map usable when unavailable.
    }
  }, []);
  useEffect(() => {
    void refreshReminders();
    const timer = window.setInterval(() => {
      void refreshReminders();
    }, 30_000);
    return () => window.clearInterval(timer);
  }, [refreshReminders]);
  useEffect(() => {
    void refreshReminders();
  }, [snapshot?.etag, refreshReminders]);

  // One evaluation pass per server update / permission change: prune stale
  // snoozes, fire browser notifications for due/soon reminders exactly once,
  // and persist snooze + dedupe state locally.
  useEffect(() => {
    // Never prune local snoozes before the first server projection arrives:
    // an initial empty list must not erase persisted state on reload.
    if (!remindersLoaded) return;
    const now = Date.now();
    const canNotify = reminderPermission === "granted";
    const tick = reminderTick(reminders, reminderStateRef.current, now, canNotify);
    if (!reminderStateEqual(tick.state, reminderStateRef.current)) {
      reminderStateRef.current = tick.state;
      setReminderState(tick.state);
      saveReminderState(tick.state);
    }
    for (const reminder of tick.toNotify) {
      const copy = reminderNotification(reminder);
      try {
        const notification = new Notification(copy.title, {
          body: copy.body,
          tag: reminder.key,
        });
        notification.onclick = () => {
          window.focus();
          notification.close();
        };
      } catch {
        // Notification construction can fail (e.g. non-window contexts).
      }
    }
  }, [reminders, reminderPermission, remindersLoaded]);

  const enableReminderNotifications = useCallback(async () => {
    if (typeof Notification === "undefined") {
      setReminderPermission("unsupported");
      return;
    }
    try {
      const result = await Notification.requestPermission();
      setReminderPermission(result);
    } catch {
      setReminderPermission(Notification.permission);
    }
  }, []);

  const snoozeReminderKey = useCallback((key: string) => {
    const now = Date.now();
    const next = snoozeReminder(reminderStateRef.current, key, now);
    reminderStateRef.current = next;
    setReminderState(next);
    saveReminderState(next);
  }, []);

  const openReminders = useCallback(() => {
    setRemindersOpen(true);
    void refreshReminders();
  }, [refreshReminders]);

  // Live sync: the server emits graph.changed for every write (HTTP, MCP or
  // background). Debounce bursts, refresh silently, and fall back to a 2s poll
  // while the EventSource is reconnecting.
  useEffect(() => {
    let disposed = false;
    let source: EventSource | null = null;
    let debounceTimer: number | null = null;
    let pollTimer: number | null = null;
    let resyncOnOpen = false;

    const runRefresh = () => {
      if (disposed) return;
      if (syncOnlineRef.current) setSyncState("syncing");
      void refreshSnapshot().finally(() => {
        if (disposed) return;
        setSyncState(syncOnlineRef.current ? "live" : "offline");
      });
    };
    const scheduleRefresh = () => {
      if (disposed || debounceTimer !== null) return;
      debounceTimer = window.setTimeout(() => {
        debounceTimer = null;
        runRefresh();
      }, 150);
    };
    const startPolling = () => {
      if (pollTimer !== null || disposed) return;
      pollTimer = window.setInterval(() => {
        void refreshSnapshot();
      }, 2000);
    };
    const stopPolling = () => {
      if (pollTimer !== null) {
        window.clearInterval(pollTimer);
        pollTimer = null;
      }
    };
    const onVisibility = () => {
      if (!document.hidden) scheduleRefresh();
    };
    const onError = () => {
      if (disposed) return;
      resyncOnOpen = true;
      syncOnlineRef.current = false;
      setSyncState("offline");
      startPolling();
    };

    if (typeof EventSource === "undefined") {
      setSyncState("offline");
      startPolling();
    } else {
      source = new EventSource("/api/v1/events");
      source.onopen = () => {
        if (disposed) return;
        syncOnlineRef.current = true;
        setSyncState("live");
        stopPolling();
        if (resyncOnOpen) {
          resyncOnOpen = false;
          scheduleRefresh();
        }
      };
      source.onerror = onError;
      source.addEventListener("graph.changed", scheduleRefresh);
    }
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      disposed = true;
      source?.close();
      if (debounceTimer !== null) window.clearTimeout(debounceTimer);
      stopPolling();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [refreshSnapshot]);

  const index = useMemo(() => (snapshot ? buildIndex(snapshot) : null), [snapshot]);

  // External writes can remove the selected node: close the detail children
  // rather than leaving a stale view. Surviving nodes keep their selection.
  useEffect(() => {
    if (!index) return;
    if (selected && !indexHasNode(index, selected)) {
      setSelected(null);
      setSelectedKeys(new Set());
      setDetailsOpen(false);
      return;
    }
    setSelectedKeys((prev) => {
      if (prev.size === 0) return prev;
      const next = new Set([...prev].filter((key) => indexHasNode(index, key)));
      return next.size === prev.size ? prev : next;
    });
  }, [index, selected]);

  // Single selection and visual selection share one set; the primary node
  // drives navigation, the detail pseudo-children and "what does i/m/dd act on".
  const selectOnly = useCallback((key: string | null) => {
    setSelected(key);
    setSelectedKeys(new Set(key ? [key] : []));
    if (!key) setDetailsOpen(false);
  }, []);

  // Background click is a direct "get out of the way": close the details and
  // clear the selection in one gesture (Esc keeps its two-step behaviour).
  const clearSelectionNow = useCallback(() => {
    setDetailsOpen(false);
    selectOnly(null);
  }, [selectOnly]);

  // Camera helpers: the canvas is controlled from here so keyboard zoom, pan
  // and "focus" (centre without selecting) share one source of truth.
  const focusOn = useCallback(
    (key: string | null) => {
      if (!key || canvasSize.w === 0) return;
      const pos = positions.get(key);
      if (!pos) return;
      const visibleWidth = Math.max(200, canvasSize.w - (chatOpen ? CHAT_WIDTH : 0));
      setViewport(centerOn(pos, viewport.zoom, { w: visibleWidth, h: canvasSize.h }));
    },
    [positions, canvasSize, viewport.zoom, detailsOpen, chatOpen],
  );

  const focusReminder = useCallback(
    (noteID: string) => {
      const key = noteNodeKey(noteID);
      setRemindersOpen(false);
      selectOnly(key);
      focusOn(key);
    },
    [selectOnly, focusOn],
  );

  const openNoteByID = useCallback(
    (noteID: string) => {
      const key = noteNodeKey(noteID);
      setBodyPreviewFor(null);
      setDetailsOpen(true);
      selectOnly(key);
      focusOn(key);
    },
    [selectOnly, focusOn],
  );

  const openWikiLink = useCallback(
    (target: string) => {
      if (!index) return;
      const resolution = resolveWikiTarget(target, index.notes.values());
      if (resolution.status === "resolved" && resolution.note) {
        openNoteByID(resolution.note.id);
      } else if (resolution.status === "ambiguous") {
        setWikiPicker({ target, matches: resolution.matches });
      }
    },
    [index, openNoteByID],
  );

  const resolveWikiForPreview = useCallback(
    (target: string): "resolved" | "missing" | "ambiguous" =>
      index ? resolveWikiTarget(target, index.notes.values()).status : "missing",
    [index],
  );

  const visibleReminderCount = useMemo(
    () => visibleReminders(reminders, reminderState, Date.now()).length,
    [reminders, reminderState],
  );

  const fitPositions = useCallback(
    (map: Map<string, Vec>) => {
      if (map.size === 0 || canvasSize.w === 0) return;
      let minX = Infinity;
      let minY = Infinity;
      let maxX = -Infinity;
      let maxY = -Infinity;
      for (const pos of map.values()) {
        minX = Math.min(minX, pos.x);
        minY = Math.min(minY, pos.y);
        maxX = Math.max(maxX, pos.x);
        maxY = Math.max(maxY, pos.y);
      }
      const visibleWidth = Math.max(200, canvasSize.w - (chatOpen ? CHAT_WIDTH : 0));
      setViewport(fitViewport({ minX, minY, maxX, maxY }, visibleWidth, canvasSize.h));
    },
    [canvasSize, detailsOpen, chatOpen],
  );

  const zoomBy = useCallback(
    (factor: number) => {
      if (canvasSize.w === 0) return;
      const center = { x: canvasSize.w / 2, y: canvasSize.h / 2 };
      setViewport((v) => zoomAt(v, center, v.zoom * factor));
    },
    [canvasSize],
  );

  const resetZoom = useCallback(() => {
    if (canvasSize.w === 0) return;
    const center = { x: canvasSize.w / 2, y: canvasSize.h / 2 };
    setViewport((v) => zoomAt(v, center, 1));
  }, [canvasSize]);

  const panByScreen = useCallback((dx: number, dy: number) => {
    setViewport((v) => panBy(v, dx, dy));
  }, []);

  const moveNodes = useCallback(
    async (moves: { ref: NodeRef; pos: Vec }[]) => {
      // Optimistic: the canvas follows the pointer, persistence follows.
      setPositions((prev) => {
        const next = new Map(prev);
        for (const m of moves) next.set(nodeKey(m.ref), m.pos);
        return next;
      });
      try {
        await api.putCanvasNodes(
          moves.map((m) => {
            const key = nodeKey(m.ref);
            return {
              kind: m.ref.kind,
              id: m.ref.id,
              x: m.pos.x,
              y: m.pos.y,
              pinned: pinned.has(key),
            };
          }),
        );
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      }
    },
    [pinned],
  );

  const uploadFiles = useCallback(
    async (noteID: string, files: File[]) => {
      if (files.length === 0) return;
      setBusy(true);
      try {
        for (const file of files) {
          await api.uploadAttachment(noteID, file);
        }
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  const linkAttachment = useCallback(
    async (attachmentID: string, noteID: string) => {
      setBusy(true);
      try {
        await api.linkAttachment(attachmentID, noteID);
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  const unlinkAttachment = useCallback(
    async (attachmentID: string, noteID: string) => {
      setBusy(true);
      try {
        await api.unlinkAttachment(attachmentID, noteID);
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  const handleDrop = useCallback(
    (ref: NodeRef | null, files: File[]) => {
      if (!ref || ref.kind !== "note") {
        setError("Drop files onto a note — file nodes are attachments themselves.");
        return;
      }
      void uploadFiles(ref.id, files);
    },
    [uploadFiles],
  );

  const pushUndo = useCallback((entry: UndoEntry) => {
    undoRef.current.push(entry);
    setUndoDepth(undoRef.current.length);
  }, []);

  const runUndo = useCallback(async () => {
    const entry = undoRef.current.pop();
    if (!entry) return;
    setUndoDepth(undoRef.current.length);
    setBusy(true);
    try {
      await entry.undo();
      await load();
      setError(null);
    } catch (err) {
      // Keep the failed operation on the stack so it can be retried/inspected.
      undoRef.current.push(entry);
      setUndoDepth(undoRef.current.length);
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [load]);

  const createNote = useCallback(
    async (mode: "sibling" | "child" | "root", selectedKey: string | null) => {
      if (!index) return;
      const selectedID = noteIDFromKey(selectedKey);
      const visibleWidth = Math.max(200, canvasSize.w - (chatOpen ? CHAT_WIDTH : 0));
      let anchor = screenToWorld(viewport, {
        x: (canvasSize.w || visibleWidth) / 2,
        y: canvasSize.h / 2,
      });
      let angle = 0;
      if (selectedID && mode !== "root") {
        const selectedPos = positions.get(noteNodeKey(selectedID));
        if (selectedPos) anchor = selectedPos;
        const children = index.edges.filter(
          (e) =>
            e.kind === "part_of" &&
            e.from.kind === "note" &&
            e.to.kind === "note" &&
            e.to.id === selectedID,
        ).length;
        angle = mode === "child" ? children * 2.4 : 0.9 + children * 0.9;
      }
      const pos = placeNear(anchor, positions.values(), angle);
      setBusy(true);
      try {
        const created = await api.createNote({ type: "info", title: "Untitled" });
        if (selectedID) {
          if (mode === "child") {
            await api.addRelation(created.id, selectedID, "part_of");
          } else if (mode === "sibling") {
            for (const parent of siblingParents(index, selectedID)) {
              await api.addRelation(created.id, parent, "part_of");
            }
          }
        }
        await api.putCanvasNodes([{ kind: "note", id: created.id, x: pos.x, y: pos.y }]);
        const createdKey = noteNodeKey(created.id);
        setPositions((prev) => new Map(prev).set(createdKey, pos));
        pushUndo({
          label: "create",
          undo: async () => {
            await api.deleteNote(created.id);
          },
        });
        await load();
        selectOnly(createdKey);
        setRename({ id: created.id, value: created.title });
        setViewport(centerOn(pos, viewport.zoom, { w: visibleWidth, h: canvasSize.h }));
        setError(null);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, positions, viewport, canvasSize, detailsOpen, chatOpen, load, pushUndo, selectOnly],
  );

  const startRename = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (!id || !index) return;
      const note = index.notes.get(id);
      if (note) setRename({ id, value: note.title });
    },
    [index],
  );

  const submitRename = useCallback(async () => {
    if (!rename || !index) return;
    const previous = index.notes.get(rename.id)?.title ?? "";
    const value = rename.value.trim();
    setRename(null);
    if (!value || value === previous) return;
    setBusy(true);
    try {
      await api.updateNote(rename.id, { title: value });
      pushUndo({
        label: "rename",
        undo: async () => {
          await api.updateNote(rename.id, { title: previous });
        },
      });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [rename, index, load, pushUndo]);

  const startEditBody = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (id && index?.notes.has(id)) setBodyEdit({ id });
    },
    [index],
  );

  const saveBody = useCallback(
    async (body: string) => {
      if (!bodyEdit || !index) return;
      const id = bodyEdit.id;
      const previous = index.notes.get(id)?.body ?? "";
      setBodyEdit(null);
      if (body === previous) return;
      setBusy(true);
      try {
        await api.updateNote(id, { body });
        pushUndo({
          label: "body",
          undo: async () => {
            await api.updateNote(id, { body: previous });
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [bodyEdit, index, load, pushUndo],
  );

  const deleteEntities = useCallback(
    async (noteIDs: string[], attachmentIDs: string[]) => {
      const notes = [...new Set(noteIDs)].filter((id) => index?.notes.has(id)).sort();
      const attachments = [...new Set(attachmentIDs)]
        .filter((id) => index?.attachments.has(id))
        .sort();
      if (notes.length === 0 && attachments.length === 0) {
        setError("Nothing to delete in this selection.");
        return;
      }
      setBusy(true);
      try {
        for (const id of notes) await api.deleteNote(id);
        for (const id of attachments) await api.deleteAttachment(id);
        pushUndo({
          label: `delete ${notes.length + attachments.length}`,
          undo: async () => {
            for (const id of notes) await api.restoreNote(id);
            for (const id of attachments) await api.restoreAttachment(id);
          },
        });
        selectOnly(null);
        await load();
        setError(null);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo, selectOnly],
  );

  const deleteNotes = useCallback(
    async (ids: string[]) => deleteEntities(ids, []),
    [deleteEntities],
  );

  const requestDeleteAttachments = useCallback(
    (ids: string[]) => {
      const unique = [...new Set(ids)].filter((id) => index?.attachments.has(id));
      if (unique.length === 0) {
        setError("Attachment not found.");
        return;
      }
      const shared = unique.filter(
        (id) => notesUsingAttachment(index!, id).linked.length > 0,
      ).length;
      setConfirmDeleteSelection({ notes: [], attachments: unique, shared });
    },
    [index, deleteEntities],
  );

  const deleteNode = useCallback(
    (_selectedKey: string | null) => {
      const refs = [...selectedKeys].map((key) => parseNodeKey(key));
      const notes = refs.filter((ref) => ref.kind === "note").map((ref) => ref.id);
      const attachments = refs
        .filter((ref) => ref.kind === "attachment")
        .map((ref) => ref.id);
      // A note selection may include its attachments (subtree). Keep the
      // Stage-13 rule for notes: deleting notes never deletes shared media.
      if (notes.length > 0) {
        return deleteEntities(notes, []);
      }
      if (attachments.length > 0) {
        const shared = attachments.filter(
          (id) => index && notesUsingAttachment(index, id).linked.length > 0,
        ).length;
        if (shared > 0) {
          setConfirmDeleteSelection({ notes: [], attachments, shared });
          return;
        }
      }
      return deleteEntities([], attachments);
    },
    [selectedKeys, index, deleteEntities],
  );

  const startMove = useCallback(
    (_selectedKey: string | null) => {
      if (!index) return;
      // Only re-parent selection roots: descendants follow their parent.
      const roots = selectionRoots(index, selectedKeys).filter(
        (key) => parseNodeKey(key).kind === "note",
      );
      if (roots.length === 0) return;
      const ids = roots.map((key) => parseNodeKey(key).id);
      const parents: Record<string, string[]> = {};
      for (const id of ids) parents[id] = siblingParents(index, id);
      setMove({ ids, parents });
    },
    [index, selectedKeys],
  );

  const submitMove = useCallback(
    async (targetID: string) => {
      if (!move) return;
      const plans = move.ids.map((id) => ({
        id,
        plan: movePlan(id, move.parents[id] ?? [], targetID),
      }));
      const active = plans.filter((p) => p.plan.remove.length > 0 || p.plan.add);
      setMove(null);
      if (active.length === 0) return;
      setBusy(true);
      try {
        for (const p of active) {
          for (const r of p.plan.remove) await api.removeRelation(r.from, r.to, r.kind);
          if (p.plan.add) await api.addRelation(p.plan.add.from, p.plan.add.to, p.plan.add.kind);
        }
        pushUndo({
          label: `move ${active.length}`,
          undo: async () => {
            for (const p of active) {
              if (p.plan.add) {
                await api.removeRelation(p.plan.add.from, p.plan.add.to, p.plan.add.kind);
              }
              for (const r of p.plan.remove) await api.addRelation(r.from, r.to, r.kind);
            }
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [move, load, pushUndo],
  );

  const selectSubtree = useCallback(() => {
    if (!index || !selected) return;
    setSelectedKeys(subtreeKeys(index, selected));
  }, [index, selected]);

  const arrange = useCallback(async () => {
    if (!index) return;
    setBusy(true);
    try {
      const pinnedPositions = new Map<string, Vec>();
      for (const key of pinned) {
        const pos = positions.get(key);
        if (pos) pinnedPositions.set(key, pos);
      }
      let arranged: Map<string, Vec>;
      if (selected) {
        // Subtree arrange: the root stays, descendants fan away from its
        // parent, and every foreign node is treated as an obstacle.
        const keys = subtreeWithAttachments(index, subtreeKeys(index, selected));
        const approxSize = (key: string): { w: number; h: number } => {
          const ref = parseNodeKey(key);
          if (ref.kind === "attachment") return { w: 132, h: 132 };
          const note = index.notes.get(ref.id);
          return { w: 260, h: note?.body?.trim() ? 220 : 70 };
        };
        const obstacles = index.nodes
          .filter((ref) => !keys.has(nodeKey(ref)))
          .flatMap((ref) => {
            const key = nodeKey(ref);
            const pos = positions.get(key);
            if (!pos) return [];
            const size = approxSize(key);
            return [{ x: pos.x - size.w / 2, y: pos.y - size.h / 2, w: size.w, h: size.h }];
          });
        const parentEdge = index.edges.find(
          (e) =>
            e.kind === "part_of" &&
            e.from.kind === "note" &&
            nodeKey(e.from) === selected &&
            e.to.kind === "note",
        );
        const parentPos = parentEdge ? positions.get(nodeKey(parentEdge.to)) ?? null : null;
        const result = arrangeSubtreeLayout({
          rootKey: selected,
          rootPos: positions.get(selected) ?? { x: 0, y: 0 },
          parentPos,
          edges: index.edges,
          subtreeKeys: keys,
          obstacles,
          sizeOf: approxSize,
          pinned: pinnedPositions,
        });
        arranged = result.positions;
      } else {
        arranged = arrangeLayout({
          nodes: index.nodes,
          edges: index.edges,
          stored: new Map(),
          pinned: pinnedPositions,
          center: { x: 0, y: 0 },
        });
      }

      const merged = new Map(positions);
      for (const [key, pos] of arranged) merged.set(key, pos);
      setPositions(merged);
      await api.putCanvasNodes(
        [...arranged].map(([key, pos]) => {
          const ref = parseNodeKey(key);
          return { kind: ref.kind, id: ref.id, x: pos.x, y: pos.y, pinned: pinned.has(key) };
        }),
      );
      if (selected) focusOn(selected);
      else fitPositions(merged);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [index, selected, positions, pinned, focusOn, fitPositions]);

  const fit = useCallback(() => fitPositions(positions), [fitPositions, positions]);

  const togglePanelForSelection = useCallback(() => {
    if (!selected) return;
    const next = !detailsOpen;
    // Opening the pseudo-children pans the selected node to the centre of
    // the map so the surrounding cards fit inside the viewport.
    if (next) focusOn(selected);
    setDetailsOpen(next);
  }, [selected, detailsOpen, focusOn]);

  // Double-click: same node toggles detail children, another node selects and opens.
  const togglePanelFor = useCallback(
    (key: string) => {
      if (selected === key) {
        setDetailsOpen((open) => !open);
      } else {
        selectOnly(key);
        focusOn(key);
        setDetailsOpen(true);
      }
    },
    [selected, selectOnly, focusOn],
  );

  const openSearch = useCallback(() => {
    searchOriginRef.current = selected;
    setSearchOpen(true);
  }, [selected]);

  const closeSearch = useCallback(() => {
    setSearchOpen(false);
    selectOnly(searchOriginRef.current);
  }, [selectOnly]);

  const confirmSearch = useCallback(
    (key: string) => {
      setSearchOpen(false);
      selectOnly(key);
      setDetailsOpen(true);
      focusOn(key);
    },
    [selectOnly, focusOn],
  );

  const noteSearchMatches = useCallback((keys: string[], active: string | null) => {
    lastSearchRef.current = { keys, index: active ? keys.indexOf(active) : -1 };
  }, []);

  const stepSearch = useCallback(
    (delta: number) => {
      const { keys, index } = lastSearchRef.current;
      if (keys.length === 0) return;
      const current = selected && keys.includes(selected) ? keys.indexOf(selected) : index;
      const next = (((current + delta) % keys.length) + keys.length) % keys.length;
      lastSearchRef.current = { keys, index: next };
      selectOnly(keys[next]);
      focusOn(keys[next]);
    },
    [selected, selectOnly, focusOn],
  );

  const searchItems = useMemo<PickerItem[]>(() => {
    if (!index) return [];
    const items: PickerItem[] = [];
    for (const note of index.notes.values()) {
      items.push({
        key: noteNodeKey(note.id),
        primary: note.title,
        secondary: note.type,
        tags: note.tags ?? [],
        noteType: note.type,
        taskStatus: note.task?.status,
        privacy: note.privacy,
        keywords: `${note.type} ${(note.tags ?? []).join(" ")} ${note.body ?? ""}`,
      });
    }
    for (const attachment of index.attachments.values()) {
      items.push({
        key: nodeKey(attachmentRef(attachment.id)),
        primary: attachment.filename,
        secondary: "file",
        privacy: attachment.privacy,
        keywords: `${attachment.mime} ${attachment.title ?? ""} ${attachment.site_name ?? ""} ${attachment.kind ?? "file"}`,
      });
    }
    return items;
  }, [index]);

  const tagPool = useMemo(() => (index ? collectTags(index) : []), [index]);

  const applyTags = useCallback(
    async (noteID: string, tags: string[]) => {
      if (!index) return;
      const previous = index.notes.get(noteID)?.tags ?? [];
      const next = [...new Set(tags)];
      const unchanged =
        next.length === previous.length && next.every((tag, i) => tag === previous[i]);
      if (unchanged) return;
      setBusy(true);
      try {
        await api.updateNote(noteID, { tags: next });
        pushUndo({
          label: "tags",
          undo: async () => {
            await api.updateNote(noteID, { tags: previous });
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo],
  );

  const startEditTags = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (!id || !index) return;
      const note = index.notes.get(id);
      if (note) setTagsEdit({ id, tags: note.tags ?? [] });
    },
    [index],
  );

  const saveTags = useCallback(
    async (tags: string[]) => {
      if (!tagsEdit) return;
      const id = tagsEdit.id;
      setTagsEdit(null);
      await applyTags(id, tags);
    },
    [tagsEdit, applyTags],
  );

  const removeTag = useCallback(
    (noteID: string, tag: string) => {
      const current = index?.notes.get(noteID)?.tags ?? [];
      void applyTags(
        noteID,
        current.filter((t) => t !== tag),
      );
    },
    [index, applyTags],
  );

  const startRelate = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (id && index?.notes.has(id)) setRelate({ sourceID: id, kind: null });
    },
    [index],
  );

  const startRelateKind = useCallback(
    (selectedKey: string | null, kind: RelatableKind) => {
      const id = noteIDFromKey(selectedKey);
      if (id && index?.notes.has(id)) setRelate({ sourceID: id, kind });
    },
    [index],
  );

  const startProperties = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (id && index?.notes.has(id)) setPropertiesFor(id);
    },
    [index],
  );

  const startPreviewBody = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (id && index?.notes.has(id)) setBodyPreviewFor(id);
    },
    [index],
  );

  const copySelectedBody = useCallback(
    async (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      const note = id ? index?.notes.get(id) : undefined;
      if (!note) return;
      const text = renderMarkdownText(note.body ?? "");
      if (!text) {
        setError("This note has no body text to copy.");
        return;
      }
      try {
        await copyText(text);
        setError(null);
        setCopyNotice("Body copied as plain text");
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      }
    },
    [index],
  );

  const startEditTask = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      const note = id ? index?.notes.get(id) : undefined;
      if (!note) return;
      // Attributes belong to task notes. On any other note, make `a` useful by
      // opening the type picker (press P also works) instead of silently doing
      // nothing.
      if (note.task && id) setTaskEditFor(id);
      else setPropertiesFor(note.id);
    },
    [index],
  );

  const saveTask = useCallback(
    async (task: TaskAttributes) => {
      const id = taskEditFor;
      if (!id) return;
      const previous = index?.notes.get(id)?.task;
      if (!previous) return;
      setTaskEditFor(null);
      setBusy(true);
      try {
        await api.replaceTask(id, task);
        pushUndo({
          label: "task",
          undo: async () => {
            await api.replaceTask(id, previous);
          },
        });
        await load();
        setError(null);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [taskEditFor, index, load, pushUndo],
  );

  const demoteTask = useCallback(
    async (id: string): Promise<string | null> => {
      const previous = index?.notes.get(id)?.task;
      if (!previous) return "This note is not a task.";
      setBusy(true);
      try {
        await api.demoteNote(id);
        pushUndo({
          label: "convert to info",
          undo: async () => {
            await api.convertType(id, "task");
            await api.replaceTask(id, previous);
          },
        });
        await load();
        setError(null);
        return null;
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        return /children or dependents/i.test(message)
          ? `${message}. Move or remove its children/dependents first.`
          : message;
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo],
  );

  const removeTaskType = useCallback(async (): Promise<string | null> => {
    if (!taskEditFor) return "No task selected.";
    return demoteTask(taskEditFor);
  }, [taskEditFor, demoteTask]);

  const startConvertInfo = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (!id || !index?.notes.get(id)?.task) {
        setError("Only task notes can be converted to info.");
        return;
      }
      setConfirmConvertFor(id);
    },
    [index],
  );

  const runExecution = useCallback(
    (mode: "toggle" | "defer" | "cancel") => {
      // Serialize execution actions: pressing x then C quickly must cancel the
      // session that x just opened, not race the start request.
      const task = async () => {
        const id = noteIDFromKey(selected);
        if (!id) return;
        if (!index?.notes.get(id)?.task) {
          setError("Execution sessions are only available for tasks.");
          return;
        }
        setBusy(true);
        try {
          const history = await api.listExecutions(id);
          const open = history.find((execution) => execution.status === "open");
          if (mode === "toggle" && !open) {
            await api.startExecution(id);
          } else if (!open) {
            setError("This task has no open work session.");
            return;
          } else {
            const status =
              mode === "toggle" ? "done" : mode === "defer" ? "deferred" : "cancelled";
            await api.endExecution(id, status, elapsedMinutes(open.started_at));
          }
          setExecutionVersion((version) => version + 1);
          setError(null);
        } catch (err) {
          setError(err instanceof Error ? err.message : String(err));
        } finally {
          setBusy(false);
        }
      };
      executionChain.current = executionChain.current.then(task, task);
      return executionChain.current;
    },
    [selected, index],
  );

  const openChat = useCallback(() => {
    setChatOpen(true);
    setDetailsOpen(false);
  }, []);

  const addChatMapPoint = useCallback((world: Vec) => {
    setChatContext((prev) => ({
      ...prev,
      mapPoint: {
        x: Math.round(world.x * 100) / 100,
        y: Math.round(world.y * 100) / 100,
      },
    }));
    setChatOpen(true);
    setDetailsOpen(false);
  }, []);

  const selectedNoteIDs = useMemo(() => {
    const out: string[] = [];
    for (const key of selectedKeys) {
      const ref = parseNodeKey(key);
      if (ref.kind === "note") out.push(ref.id);
    }
    return out;
  }, [selectedKeys]);

  const noteTitles = useMemo(() => {
    const titles = new Map<string, string>();
    if (index) {
      for (const [id, note] of index.notes) titles.set(id, note.title);
    }
    return titles;
  }, [index]);

  const openNow = useCallback(() => {
    setNowGoalID(null);
    setNowOpen(true);
  }, []);

  const downloadBackup = useCallback(() => {
    const link = document.createElement("a");
    link.href = "/api/v1/admin/backup";
    link.download = "";
    link.rel = "noopener";
    link.style.display = "none";
    document.body.appendChild(link);
    link.click();
    link.remove();
  }, []);

  const refreshLinkPreview = useCallback(
    async (attachmentID: string) => {
      setBusy(true);
      try {
        await api.refreshLink(attachmentID);
        await load();
        setError(null);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  const downloadExport = useCallback((format: "markdown" | "json") => {
    const link = document.createElement("a");
    link.href = api.exportURL(format);
    link.download = "";
    link.rel = "noopener";
    link.style.display = "none";
    document.body.appendChild(link);
    link.click();
    link.remove();
  }, []);

  const openGoalNext = useCallback((noteID: string) => {
    setNowGoalID(noteID);
    setNowOpen(true);
  }, []);

  const goalNextFromSelection = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (!id || index?.notes.get(id)?.type !== "goal") {
        setError("Select a goal note first.");
        return;
      }
      openGoalNext(id);
    },
    [index, openGoalNext],
  );

  const pickNow = useCallback(
    (noteID: string) => {
      const key = noteNodeKey(noteID);
      setNowOpen(false);
      selectOnly(key);
      setDetailsOpen(true);
      focusOn(key);
    },
    [selectOnly, focusOn],
  );

  const changeType = useCallback(
    async (noteID: string, noteType: string) => {
      setPropertiesFor(null);
      const previous = index?.notes.get(noteID)?.type;
      if (!previous || previous === noteType) return;
      setBusy(true);
      try {
        await api.convertType(noteID, noteType);
        pushUndo({
          label: "type",
          undo: async () => {
            await api.convertType(noteID, previous);
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo],
  );

  const changePrivacy = useCallback(
    async (noteID: string, privacy: string) => {
      setPropertiesFor(null);
      const previous = index?.notes.get(noteID)?.privacy;
      if (!previous || previous === privacy) return;
      setBusy(true);
      try {
        await api.updateNote(noteID, { privacy });
        pushUndo({
          label: "privacy",
          undo: async () => {
            await api.updateNote(noteID, { privacy: previous });
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo],
  );

  const relateTargets = useMemo(() => {
    if (!index || !relate || !relate.kind) return [];
    const blocked = new Set<string>([relate.sourceID]);
    if (relate.kind === "part_of") {
      for (const descendant of descendantNoteIDs(index, relate.sourceID)) blocked.add(descendant);
    }
    return [...index.notes.values()]
      .filter((n) => !blocked.has(n.id))
      .sort((a, b) => a.title.localeCompare(b.title))
      .map((n) => ({ id: n.id, title: n.title }));
  }, [index, relate]);

  const submitRelate = useCallback(
    async (targetID: string) => {
      if (!relate || !relate.kind) return;
      const { sourceID, kind } = relate;
      setRelate(null);
      setBusy(true);
      try {
        await api.addRelation(sourceID, targetID, kind);
        pushUndo({
          label: "relate",
          undo: async () => {
            await api.removeRelation(sourceID, targetID, kind);
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [relate, load, pushUndo],
  );

  const removeRelation = useCallback(
    async (fromID: string, toID: string, kind: string) => {
      setBusy(true);
      try {
        await api.removeRelation(fromID, toID, kind);
        pushUndo({
          label: "unlink",
          undo: async () => {
            await api.addRelation(fromID, toID, kind);
          },
        });
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [load, pushUndo],
  );

  const nudge = useCallback(
    (direction: "h" | "j" | "k" | "l", step: number) => {
      const keys = selectedKeys.size > 0 ? [...selectedKeys] : selected ? [selected] : [];
      if (keys.length === 0) return;
      const dx = direction === "h" ? -step : direction === "l" ? step : 0;
      const dy = direction === "k" ? -step : direction === "j" ? step : 0;
      const moves = keys.map((key) => {
        const pos = positions.get(key) ?? { x: 0, y: 0 };
        return { ref: parseNodeKey(key), pos: { x: pos.x + dx, y: pos.y + dy } };
      });
      void moveNodes(moves);
    },
    [selectedKeys, selected, positions, moveNodes],
  );

  // Pin protects a position from arrange; dragging and nudging still work.
  const togglePin = useCallback(async () => {
    const keys =
      selectedKeys.size > 0 ? [...selectedKeys] : selected ? [selected] : [];
    if (keys.length === 0) return;
    const makePinned = !keys.every((key) => pinned.has(key));
    const previous = new Set(pinned);
    const next = new Set(pinned);
    for (const key of keys) {
      if (makePinned) next.add(key);
      else next.delete(key);
    }
    setPinned(next);
    const nodes = keys.flatMap((key) => {
      const pos = positions.get(key);
      if (!pos) return [];
      const ref = parseNodeKey(key);
      return [
        { kind: ref.kind, id: ref.id, x: pos.x, y: pos.y, pinned: makePinned },
      ];
    });
    if (nodes.length === 0) return;
    try {
      await api.putCanvasNodes(nodes);
    } catch (err) {
      setPinned(previous);
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [selected, selectedKeys, pinned, positions]);

  const { engine } = useVimKeyboard(
    {
      index,
      positions,
      selected,
      viewport,
      size: canvasSize,
      rightInset: chatOpen ? CHAT_WIDTH : 0,
    },
    {
      onSelect: selectOnly,
      onCenter: (key) => focusOn(key),
      onArrange: () => {
        void arrange();
      },
      onFit: fit,
      onReload: () => {
        void load();
      },
      onClose: () => {
        if (detailsOpen) {
          setDetailsOpen(false);
          return;
        }
        selectOnly(null);
      },
      onTogglePanel: togglePanelForSelection,
      onSearchOpen: openSearch,
      onSearchStep: stepSearch,
      onRename: startRename,
      onEditBody: startEditBody,
      onCreate: (mode, selectedKey) => {
        void createNote(mode, selectedKey);
      },
      onDelete: (selectedKey) => {
        void deleteNode(selectedKey);
      },
      onMove: startMove,
      onUndo: () => {
        void runUndo();
      },
      onCommand: () => setCommandOpen(true),
      onSelectSubtree: selectSubtree,
      onEditTags: startEditTags,
      onRelate: startRelate,
      onRelateKind: startRelateKind,
      onTogglePin: () => {
        void togglePin();
      },
      onEditTask: startEditTask,
      onNow: openNow,
      onBackup: downloadBackup,
      onConvertInfo: startConvertInfo,
      onGoalNext: goalNextFromSelection,
      onExecution: (mode) => {
        void runExecution(mode);
      },
      onNudge: nudge,
      onMoveMode: () => {},
      onZoom: zoomBy,
      onZoomReset: resetZoom,
      onPan: panByScreen,
      onHelp: () => setHelpOpen(true),
      onProperties: startProperties,
      onPreviewBody: startPreviewBody,
      onCopyBody: () => {
        void copySelectedBody(selected);
      },
      onTrash: () => setTrashOpen(true),
    },
  );

  const detailTree = useMemo(
    () => (index && selected ? buildDetailTree(index, selected) : null),
    [index, selected],
  );
  const selectedPosition = selected ? positions.get(selected) : undefined;

  const selectedTitle = useMemo(() => {
    if (!index || !selected) return null;
    const ref = parseNodeKey(selected);
    return ref.kind === "note"
      ? index.notes.get(ref.id)?.title ?? null
      : index.attachments.get(ref.id)?.filename ?? null;
  }, [index, selected]);

  const moveCandidates = useMemo(() => {
    if (!index || !move) return [];
    const blocked = new Set<string>();
    for (const id of move.ids) {
      blocked.add(id);
      for (const descendant of descendantNoteIDs(index, id)) blocked.add(descendant);
    }
    return [...index.notes.values()]
      .filter((n) => !blocked.has(n.id))
      .sort((a, b) => a.title.localeCompare(b.title))
      .map((n) => ({ id: n.id, title: n.title }));
  }, [index, move]);

  const selectedRef = selected ? parseNodeKey(selected) : null;
  const commandContext: CommandContext = {
    hasSelection: !!selectedRef,
    hasNoteSelection: selectedRef?.kind === "note",
    arrange: () => {
      void arrange();
    },
    fit,
    center: () => focusOn(selected),
    reload: () => {
      void load();
    },
    create: (mode) => {
      void createNote(mode, selected);
    },
    rename: () => startRename(selected),
    editBody: () => startEditBody(selected),
    move: () => startMove(selected),
    deleteSelected: () => {
      void deleteNode(selected);
    },
    undo: () => {
      void runUndo();
    },
    search: openSearch,
    selectSubtree,
    clearSelection: () => selectOnly(null),
    togglePanel: togglePanelForSelection,
    editTags: () => startEditTags(selected),
    relate: () => startRelate(selected),
    togglePin: () => {
      void togglePin();
    },
    editTask: () => startEditTask(selected),
    now: openNow,
    chat: openChat,
    backup: downloadBackup,
    backups: () => setBackupsOpen(true),
    reminders: openReminders,
    exportMarkdown: () => downloadExport("markdown"),
    exportJSON: () => downloadExport("json"),
    importArchive: () => setImportOpen(true),
    convertInfo: () => startConvertInfo(selected),
    goalNext: () => goalNextFromSelection(selected),
    execution: (mode) => {
      void runExecution(mode);
    },
    help: () => setHelpOpen(true),
    properties: () => startProperties(selected),
    previewBody: () => startPreviewBody(selected),
    copyBody: () => {
      void copySelectedBody(selected);
    },
    trash: () => setTrashOpen(true),
  };

  // Paste uploads to the selected note. Clipboard files are the fastest
  // capture path on a mind map: select a node, paste, done.
  useEffect(() => {
    const onPaste = (event: ClipboardEvent) => {
      if (event.defaultPrevented) return;
      if (document.querySelector(".MuiModal-root")) return;
      if (isEditableTarget(event.target)) return;
      const files = filesFromClipboard(event.clipboardData);
      if (files.length === 0) return;
      const target = selected ? parseNodeKey(selected) : null;
      if (!target || target.kind !== "note") {
        setError("Select a note first, then paste — the file is stored on that note.");
        return;
      }
      event.preventDefault();
      void uploadFiles(target.id, files);
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  }, [selected, uploadFiles]);

  return (
    <Box sx={{ height: "100vh", display: "flex", flexDirection: "column", bgcolor: "background.default" }}>
      <AppToolbar
        etag={snapshot?.etag}
        backupStatus={backupStatus}
        busy={busy || loading}
        onArrange={() => {
          void arrange();
        }}
        onFit={fit}
        onReload={() => {
          void load();
        }}
        onBackup={downloadBackup}
        onBackups={() => setBackupsOpen(true)}
        reminderCount={visibleReminderCount}
        onReminders={openReminders}
        onExport={downloadExport}
        onImport={() => setImportOpen(true)}
        onChat={openChat}
      />
      {(loading || busy) && <LinearProgress sx={{ height: 2 }} />}
      <Box sx={{ flex: 1, minHeight: 0, display: "flex", position: "relative" }}>
        {index ? (
          <CanvasView
            index={index}
            positions={positions}
            pinned={pinned}
            viewport={viewport}
            onViewportChange={setViewport}
            onResize={setCanvasSize}
            selected={selected}
            rightInset={chatOpen ? CHAT_WIDTH : 0}
            selectedKeys={selectedKeys}
            onSelect={selectOnly}
            onBackgroundClick={clearSelectionNow}
            onMove={(moves) => {
              void moveNodes(moves);
            }}
            onTogglePanel={togglePanelFor}
            onDropFiles={handleDrop}
            onMapPoint={addChatMapPoint}
          />
        ) : (
          <Box sx={{ flex: 1, display: "grid", placeItems: "center" }}>
            <CircularProgress size={28} />
          </Box>
        )}
        {index && detailsOpen && selected && !chatOpen && detailTree && selectedPosition && (
          <DetailChildren
            index={index}
            tree={detailTree}
            rootPos={selectedPosition}
            positions={positions}
            viewport={viewport}
            onViewportChange={setViewport}
            pinned={pinned.has(selected)}
            executionVersion={executionVersion + syncVersion}
            onCopied={() => setCopyNotice("Body copied as plain text")}
            actions={{
              busy,
              onAttach: (noteID, files) => {
                void uploadFiles(noteID, files);
              },
              onLink: (attachmentID, noteID) => {
                void linkAttachment(attachmentID, noteID);
              },
              onUnlink: (attachmentID, noteID) => {
                void unlinkAttachment(attachmentID, noteID);
              },
              onTogglePin: () => {
                void togglePin();
              },
              onTask: (noteID) => setTaskEditFor(noteID),
              onGoalNext: (noteID) => openGoalNext(noteID),
              onRename: (noteID) => setRename({ id: noteID, value: index.notes.get(noteID)?.title ?? "" }),
              onEditBody: (noteID) => setBodyEdit({ id: noteID }),
              onEditTags: (noteID) =>
                setTagsEdit({ id: noteID, tags: index.notes.get(noteID)?.tags ?? [] }),
              onRemoveTag: (noteID, tag) => {
                void removeTag(noteID, tag);
              },
              onRelate: (noteID) => setRelate({ sourceID: noteID, kind: null }),
              onRemoveRelation: (fromID, toID, kind) => {
                void removeRelation(fromID, toID, kind);
              },
              onPreview: (attachmentID) => setPreviewID(attachmentID),
              onDeleteAttachment: (attachmentID) => requestDeleteAttachments([attachmentID]),
              onAddLink: (noteID) => setLinkForNote(noteID),
              onAddDrawing: (noteID) => setDrawingFor({ noteID }),
              onEditDrawing: (attachmentID) => {
                const attachment = index?.attachments.get(attachmentID);
                if (attachment) setDrawingFor({ noteID: attachment.note_id, attachmentID });
              },
              onRefreshLink: (attachmentID) => {
                void refreshLinkPreview(attachmentID);
              },
              onFocus: (key) => focusOn(key),
              onProperties: (noteID) => setPropertiesFor(noteID),
              onPreviewBody: (noteID) => setBodyPreviewFor(noteID),
              onMove: (noteID) =>
                setMove({
                  ids: [noteID],
                  parents: { [noteID]: siblingParents(index, noteID) },
                }),
              onDelete: (noteID) => {
                void deleteNotes([noteID]);
              },
              onWikiLink: openWikiLink,
              onWikiNote: openNoteByID,
            }}
          />
        )}
        <ChatPanel
          open={chatOpen}
          onClose={() => setChatOpen(false)}
          context={chatContext}
          onContextChange={setChatContext}
          selectedNoteIDs={selectedNoteIDs}
          noteTitles={noteTitles}
        />
        {error && (
          <Alert
            severity="error"
            data-testid="error-banner"
            onClose={() => setError(null)}
            sx={{ position: "absolute", left: 16, right: 16, bottom: 16 }}
          >
            {error}
          </Alert>
        )}
        {/* Bottom bars overlay the canvas: opening search/palette/rename/tags
            must never resize the map. */}
        <Box
          sx={{
            position: "absolute",
            left: 0,
            right: 0,
            bottom: 0,
            zIndex: 9,
            display: "flex",
            flexDirection: "column",
          }}
        >
          <SearchBar
            open={searchOpen}
            items={searchItems}
            onPreview={(key) => {
              if (key) selectOnly(key);
            }}
            onConfirm={confirmSearch}
            onClose={closeSearch}
            onMatches={noteSearchMatches}
          />
          <CommandBar
            open={commandOpen}
            context={commandContext}
            onClose={() => setCommandOpen(false)}
          />
          {rename && (
            <RenameBar
              value={rename.value}
              onChange={(value) => setRename({ ...rename, value })}
              onSubmit={() => {
                void submitRename();
              }}
              onCancel={() => setRename(null)}
            />
          )}
          {tagsEdit && (
            <TagsBar
              tags={tagsEdit.tags}
              allTags={tagPool}
              onSave={(tags) => {
                void saveTags(tags);
              }}
              onCancel={() => setTagsEdit(null)}
            />
          )}
        </Box>
      </Box>
      <StatusBar
        syncState={syncState}
        engine={engine}
        selectedTitle={selectedTitle}
        undoDepth={undoDepth}
        selectionCount={selectedKeys.size}
      />
      <MoveDialog
        open={!!move}
        candidates={moveCandidates}
        onPick={(id) => {
          void submitMove(id);
        }}
        onClose={() => setMove(null)}
      />
      <RelateDialog
        open={!!relate}
        sourceTitle={relate ? index?.notes.get(relate.sourceID)?.title ?? "" : ""}
        kind={relate?.kind ?? null}
        targets={relateTargets}
        onPickKind={(kind) => setRelate((r) => (r ? { ...r, kind } : r))}
        onPickTarget={(id) => {
          void submitRelate(id);
        }}
        onClose={() => setRelate(null)}
      />
      <Lightbox
        attachment={previewID ? index?.attachments.get(previewID) ?? null : null}
        onClose={() => setPreviewID(null)}
      />
      <HelpDialog open={helpOpen} onClose={() => setHelpOpen(false)} />
      <PropertiesDialog
        open={!!propertiesFor}
        note={propertiesFor ? index?.notes.get(propertiesFor) ?? null : null}
        onPickType={(noteType) => {
          if (propertiesFor) void changeType(propertiesFor, noteType);
        }}
        onPickPrivacy={(privacy) => {
          if (propertiesFor) void changePrivacy(propertiesFor, privacy);
        }}
        onClose={() => setPropertiesFor(null)}
      />
      <MarkdownPreviewDialog
        open={!!bodyPreviewFor}
        title={bodyPreviewFor ? index?.notes.get(bodyPreviewFor)?.title ?? "Note" : "Note"}
        body={bodyPreviewFor ? index?.notes.get(bodyPreviewFor)?.body ?? "" : ""}
        onCopied={() => setCopyNotice("Body copied as plain text")}
        onClose={() => setBodyPreviewFor(null)}
        resolveWiki={resolveWikiForPreview}
        onWikiLink={openWikiLink}
      />
      <WikiLinkPickerDialog
        open={!!wikiPicker}
        title={wikiPicker ? `Open wiki link: ${wikiPicker.target}` : "Choose note"}
        options={(wikiPicker?.matches ?? []).map((note) => ({
          key: note.id,
          primary: note.title,
          secondary: note.type,
        }))}
        onPick={(noteID) => {
          setWikiPicker(null);
          openNoteByID(noteID);
        }}
        onClose={() => setWikiPicker(null)}
      />
      <TaskDialog
        open={!!taskEditFor}
        note={taskEditFor ? index?.notes.get(taskEditFor) ?? null : null}
        onSave={(task) => {
          void saveTask(task);
        }}
        onRemoveTask={removeTaskType}
        onClose={() => setTaskEditFor(null)}
      />
      <NowDialog
        open={nowOpen}
        goal={nowGoalID ? index?.notes.get(nowGoalID) ?? null : null}
        onPick={pickNow}
        onClose={() => setNowOpen(false)}
      />
      <LinkDialog
        open={!!linkForNote}
        noteID={linkForNote}
        onAdded={() => {
          void load();
        }}
        onClose={() => setLinkForNote(null)}
      />
      <DrawingDialog
        open={!!drawingFor}
        noteID={drawingFor?.noteID ?? null}
        attachment={
          drawingFor?.attachmentID ? index?.attachments.get(drawingFor.attachmentID) ?? null : null
        }
        onSaved={() => {
          void load();
        }}
        onClose={() => setDrawingFor(null)}
      />
      <ImportDialog
        open={importOpen}
        onImported={() => {
          void load();
        }}
        onClose={() => setImportOpen(false)}
      />
      <TrashDialog
        open={trashOpen}
        onClose={() => setTrashOpen(false)}
        onRestored={() => {
          void load();
        }}
        onNotice={(message) => setCopyNotice(message)}
      />
      <BackupManagerDialog
        open={backupsOpen}
        onClose={() => setBackupsOpen(false)}
        onChanged={() => {
          void refreshBackupStatus();
        }}
      />
      <RemindersDialog
        open={remindersOpen}
        onClose={() => setRemindersOpen(false)}
        reminders={reminders}
        state={reminderState}
        permission={reminderPermission}
        onEnableNotifications={() => {
          void enableReminderNotifications();
        }}
        onSnooze={snoozeReminderKey}
        onFocus={focusReminder}
      />
      <ConfirmDialog
        open={!!confirmDeleteSelection}
        title="Delete attachment"
        message={
          confirmDeleteSelection && confirmDeleteSelection.shared > 0
            ? `${confirmDeleteSelection.shared} attachment(s) are used by other notes. Deleting removes the file everywhere; undo (u) restores it.`
            : "The attachment will be removed from the map. Undo (u) restores it."
        }
        confirmLabel="Delete everywhere"
        onConfirm={async () => {
          const pending = confirmDeleteSelection;
          if (!pending) return "Nothing to delete.";
          await deleteEntities(pending.notes, pending.attachments);
          return null;
        }}
        onClose={() => setConfirmDeleteSelection(null)}
      />
      <ConfirmDialog
        open={!!confirmConvertFor}
        title="Convert task to info"
        message="Status, importance, effort, due and recurrence will be dropped. Relations and history stay."
        confirmLabel="Convert to info"
        onConfirm={() =>
          confirmConvertFor
            ? demoteTask(confirmConvertFor)
            : Promise.resolve("No task selected.")
        }
        onClose={() => setConfirmConvertFor(null)}
      />
      <Suspense fallback={null}>
        <BodyEditorDialog
          open={!!bodyEdit}
          title={bodyEdit ? index?.notes.get(bodyEdit.id)?.title ?? "Note" : "Note"}
          body={bodyEdit ? index?.notes.get(bodyEdit.id)?.body ?? "" : ""}
          noteTitles={index ? [...index.notes.values()].map((note) => note.title) : []}
          busy={busy}
          onSave={(body) => {
            void saveBody(body);
          }}
          onClose={() => setBodyEdit(null)}
        />
      </Suspense>
      <Snackbar
        open={copyNotice !== null}
        autoHideDuration={1800}
        onClose={() => setCopyNotice(null)}
        anchorOrigin={{ vertical: "bottom", horizontal: "center" }}
      >
        <Alert
          severity="success"
          variant="filled"
          data-testid="copy-notice"
          onClose={() => setCopyNotice(null)}
        >
          {copyNotice}
        </Alert>
      </Snackbar>
    </Box>
  );
}
