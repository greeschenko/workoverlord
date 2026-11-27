import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import CircularProgress from "@mui/material/CircularProgress";
import LinearProgress from "@mui/material/LinearProgress";
import { api } from "./api/client";
import type { GraphSnapshot } from "./api/types";
import { filesFromClipboard } from "./attachments/paste";
import { CanvasView } from "./canvas/CanvasView";
import type { CommandContext } from "./commands/registry";
import { descendantNoteIDs, movePlan, noteNodeKey, siblingParents } from "./editing/plans";
import { isEditableTarget } from "./keyboard/editable";
import { useVimKeyboard } from "./keyboard/useVimKeyboard";
import { arrangeLayout, fallbackLayout } from "./layout/layout";
import type { Vec } from "./canvas/viewport";
import { attachmentRef, buildIndex, nodeKey, parseNodeKey, type NodeRef } from "./model/graph";
import { selectionRoots, subtreeKeys } from "./model/selection";
import { AppToolbar } from "./ui/AppToolbar";
import { CommandBar } from "./ui/CommandBar";
import { Lightbox } from "./ui/Lightbox";
import type { PickerItem } from "./ui/ListPicker";
import { MoveDialog } from "./ui/MoveDialog";
import { NodeDrawer } from "./ui/NodeDrawer";
import { RelateDialog, type RelatableKind } from "./ui/RelateDialog";
import { RenameBar } from "./ui/RenameBar";
import { SearchBar } from "./ui/SearchBar";
import { StatusBar } from "./ui/StatusBar";

// CodeMirror only loads when the body editor opens, keeping the initial
// bundle small.
const BodyEditorDialog = lazy(() =>
  import("./ui/BodyEditorDialog").then((m) => ({ default: m.BodyEditorDialog })),
);

interface UndoEntry {
  label: string;
  undo: () => Promise<void>;
}

function noteIDFromKey(key: string | null): string | null {
  if (!key) return null;
  const ref = parseNodeKey(key);
  return ref.kind === "note" ? ref.id : null;
}

export default function App() {
  const [snapshot, setSnapshot] = useState<GraphSnapshot | null>(null);
  const [positions, setPositions] = useState<Map<string, Vec>>(new Map());
  const [selected, setSelected] = useState<string | null>(null);
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set());
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fitSignal, setFitSignal] = useState(0);
  const [centerSignal, setCenterSignal] = useState(0);
  const [rename, setRename] = useState<{ id: string; value: string } | null>(null);
  const [move, setMove] = useState<{ ids: string[]; parents: Record<string, string[]> } | null>(null);
  const [bodyEdit, setBodyEdit] = useState<{ id: string } | null>(null);
  const undoRef = useRef<UndoEntry[]>([]);
  const [undoDepth, setUndoDepth] = useState(0);
  const [commandOpen, setCommandOpen] = useState(false);
  const [panelOpen, setPanelOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const searchOriginRef = useRef<string | null>(null);
  const lastSearchRef = useRef<{ keys: string[]; index: number }>({ keys: [], index: -1 });
  const [tagsEdit, setTagsEdit] = useState<{ id: string; value: string } | null>(null);
  const [previewID, setPreviewID] = useState<string | null>(null);
  const [relate, setRelate] = useState<{ sourceID: string; kind: RelatableKind | null } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const snap = await api.snapshot();
      const index = buildIndex(snap);
      setPositions((prev) => {
        // Keep what is already on screen (manual drags, fallbacks for nodes
        // without a stored position); server positions overlay local ones.
        const stored = new Map(prev);
        for (const [key, pos] of index.stored) stored.set(key, pos);
        return fallbackLayout({ nodes: index.nodes, edges: index.edges, stored });
      });
      setSnapshot(snap);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const index = useMemo(() => (snapshot ? buildIndex(snapshot) : null), [snapshot]);

  // Single selection and visual selection share one set; the primary node
  // drives navigation, the detail panel and "what does i/m/dd act on".
  const selectOnly = useCallback((key: string | null) => {
    setSelected(key);
    setSelectedKeys(new Set(key ? [key] : []));
    if (!key) setPanelOpen(false);
  }, []);

  const moveNodes = useCallback(async (moves: { ref: NodeRef; pos: Vec }[]) => {
    // Optimistic: the canvas follows the pointer, persistence follows.
    setPositions((prev) => {
      const next = new Map(prev);
      for (const m of moves) next.set(nodeKey(m.ref), m.pos);
      return next;
    });
    try {
      await api.putCanvasNodes(
        moves.map((m) => ({ kind: m.ref.kind, id: m.ref.id, x: m.pos.x, y: m.pos.y })),
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, []);

  const uploadFiles = useCallback(
    async (noteID: string, files: File[]) => {
      if (files.length === 0) return;
      setBusy(true);
      try {
        let lastID: string | null = null;
        for (const file of files) {
          const uploaded = await api.uploadAttachment(noteID, file);
          lastID = uploaded.id;
        }
        await load();
        if (lastID) selectOnly(nodeKey(attachmentRef(lastID)));
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [load, selectOnly],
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
        pushUndo({
          label: "create",
          undo: async () => {
            await api.deleteNote(created.id);
          },
        });
        await load();
        selectOnly(noteNodeKey(created.id));
        setRename({ id: created.id, value: created.title });
        setError(null);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo, selectOnly],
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

  const deleteNotes = useCallback(
    async (ids: string[]) => {
      const unique = [...new Set(ids)].filter((id) => index?.notes.has(id)).sort();
      if (unique.length === 0) {
        setError("Only notes can be deleted here — files are attachments.");
        return;
      }
      setBusy(true);
      try {
        for (const id of unique) await api.deleteNote(id);
        pushUndo({
          label: `delete ${unique.length}`,
          undo: async () => {
            for (const id of unique) await api.restoreNote(id);
          },
        });
        selectOnly(null);
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [index, load, pushUndo, selectOnly],
  );

  const deleteNode = useCallback(
    (_selectedKey: string | null) => {
      const ids = [...selectedKeys]
        .map((key) => parseNodeKey(key))
        .filter((ref) => ref.kind === "note")
        .map((ref) => ref.id);
      return deleteNotes(ids);
    },
    [selectedKeys, deleteNotes],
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
      const arranged = arrangeLayout({ nodes: index.nodes, edges: index.edges, stored: index.stored });
      setPositions(arranged);
      await api.putCanvasNodes(
        [...arranged].map(([key, pos]) => {
          const ref = parseNodeKey(key);
          return { kind: ref.kind, id: ref.id, x: pos.x, y: pos.y };
        }),
      );
      setFitSignal((n) => n + 1);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [index]);

  const fit = useCallback(() => setFitSignal((n) => n + 1), []);

  const togglePanelForSelection = useCallback(() => {
    if (selected) setPanelOpen((open) => !open);
  }, [selected]);

  // Double-click: same node toggles, another node selects it and opens.
  const togglePanelFor = useCallback(
    (key: string) => {
      if (selected === key) {
        setPanelOpen((open) => !open);
      } else {
        selectOnly(key);
        setPanelOpen(true);
      }
    },
    [selected, selectOnly],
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
      setPanelOpen(true);
      setCenterSignal((n) => n + 1);
    },
    [selectOnly],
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
      setCenterSignal((n) => n + 1);
    },
    [selected, selectOnly],
  );

  const searchItems = useMemo<PickerItem[]>(() => {
    if (!index) return [];
    const items: PickerItem[] = [];
    for (const note of index.notes.values()) {
      const tags = (note.tags ?? []).map((tag) => `#${tag}`).join(" ");
      items.push({
        key: noteNodeKey(note.id),
        primary: note.title,
        secondary: `${note.type}${tags ? ` · ${tags}` : ""}`,
        keywords: `${note.type} ${(note.tags ?? []).join(" ")}`,
      });
    }
    for (const attachment of index.attachments.values()) {
      items.push({
        key: nodeKey(attachmentRef(attachment.id)),
        primary: attachment.filename,
        secondary: "file",
        keywords: attachment.mime,
      });
    }
    return items;
  }, [index]);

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
      if (note) setTagsEdit({ id, value: (note.tags ?? []).join(", ") });
    },
    [index],
  );

  const submitTags = useCallback(async () => {
    if (!tagsEdit) return;
    const tags = tagsEdit.value
      .split(",")
      .map((tag) => tag.trim())
      .filter(Boolean);
    const id = tagsEdit.id;
    setTagsEdit(null);
    await applyTags(id, tags);
  }, [tagsEdit, applyTags]);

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

  const focusAttachment = useCallback(
    (attachmentID: string) => {
      selectOnly(nodeKey(attachmentRef(attachmentID)));
      setPanelOpen(true);
      setCenterSignal((n) => n + 1);
    },
    [selectOnly],
  );

  const startRelate = useCallback(
    (selectedKey: string | null) => {
      const id = noteIDFromKey(selectedKey);
      if (id && index?.notes.has(id)) setRelate({ sourceID: id, kind: null });
    },
    [index],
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

  const { engine } = useVimKeyboard(
    { index, positions, selected },
    {
      onSelect: selectOnly,
      onCenter: () => setCenterSignal((n) => n + 1),
      onArrange: () => {
        void arrange();
      },
      onFit: fit,
      onReload: () => {
        void load();
      },
      onClose: () => {
        if (panelOpen) {
          setPanelOpen(false);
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
      onNudge: nudge,
      onMoveMode: () => {},
    },
  );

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
    center: () => setCenterSignal((n) => n + 1),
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
        busy={busy || loading}
        onArrange={() => {
          void arrange();
        }}
        onFit={fit}
        onReload={() => {
          void load();
        }}
      />
      {(loading || busy) && <LinearProgress sx={{ height: 2 }} />}
      <Box sx={{ flex: 1, minHeight: 0, display: "flex", position: "relative" }}>
        {index ? (
          <CanvasView
            index={index}
            positions={positions}
            selected={selected}
            selectedKeys={selectedKeys}
            onSelect={selectOnly}
            onMove={(moves) => {
              void moveNodes(moves);
            }}
            onTogglePanel={togglePanelFor}
            onDropFiles={handleDrop}
            fitSignal={fitSignal}
            centerSignal={centerSignal}
          />
        ) : (
          <Box sx={{ flex: 1, display: "grid", placeItems: "center" }}>
            <CircularProgress size={28} />
          </Box>
        )}
        {index && panelOpen && selected && (
          <NodeDrawer
            index={index}
            selected={selected}
            onClose={() => setPanelOpen(false)}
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
              onRename: (noteID) => setRename({ id: noteID, value: index.notes.get(noteID)?.title ?? "" }),
              onEditBody: (noteID) => setBodyEdit({ id: noteID }),
              onEditTags: (noteID) => setTagsEdit({ id: noteID, value: (index.notes.get(noteID)?.tags ?? []).join(", ") }),
              onRemoveTag: (noteID, tag) => {
                void removeTag(noteID, tag);
              },
              onRelate: (noteID) => setRelate({ sourceID: noteID, kind: null }),
              onRemoveRelation: (fromID, toID, kind) => {
                void removeRelation(fromID, toID, kind);
              },
              onPreview: (attachmentID) => setPreviewID(attachmentID),
              onFocus: (attachmentID) => focusAttachment(attachmentID),
              onMove: (noteID) =>
                setMove({
                  ids: [noteID],
                  parents: { [noteID]: siblingParents(index, noteID) },
                }),
              onDelete: (noteID) => {
                void deleteNotes([noteID]);
              },
            }}
          />
        )}
        {error && (
          <Alert
            severity="error"
            onClose={() => setError(null)}
            sx={{ position: "absolute", left: 16, right: 16, bottom: 16 }}
          >
            {error}
          </Alert>
        )}
      </Box>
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
      <CommandBar open={commandOpen} context={commandContext} onClose={() => setCommandOpen(false)} />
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
        <RenameBar
          label="tags"
          value={tagsEdit.value}
          onChange={(value) => setTagsEdit({ ...tagsEdit, value })}
          onSubmit={() => {
            void submitTags();
          }}
          onCancel={() => setTagsEdit(null)}
        />
      )}
      <StatusBar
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
      <Suspense fallback={null}>
        <BodyEditorDialog
          open={!!bodyEdit}
          title={bodyEdit ? index?.notes.get(bodyEdit.id)?.title ?? "Note" : "Note"}
          body={bodyEdit ? index?.notes.get(bodyEdit.id)?.body ?? "" : ""}
          busy={busy}
          onSave={(body) => {
            void saveBody(body);
          }}
          onClose={() => setBodyEdit(null)}
        />
      </Suspense>
    </Box>
  );
}
