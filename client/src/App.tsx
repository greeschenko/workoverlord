import { useCallback, useEffect, useMemo, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import CircularProgress from "@mui/material/CircularProgress";
import LinearProgress from "@mui/material/LinearProgress";
import { api } from "./api/client";
import type { GraphSnapshot } from "./api/types";
import { filesFromClipboard } from "./attachments/paste";
import { CanvasView } from "./canvas/CanvasView";
import { isEditableTarget } from "./keyboard/editable";
import { useVimKeyboard } from "./keyboard/useVimKeyboard";
import { arrangeLayout, fallbackLayout } from "./layout/layout";
import type { Vec } from "./canvas/viewport";
import { attachmentRef, buildIndex, nodeKey, parseNodeKey, type NodeRef } from "./model/graph";
import { AppToolbar } from "./ui/AppToolbar";
import { NodeDrawer } from "./ui/NodeDrawer";
import { StatusBar } from "./ui/StatusBar";

export default function App() {
  const [snapshot, setSnapshot] = useState<GraphSnapshot | null>(null);
  const [positions, setPositions] = useState<Map<string, Vec>>(new Map());
  const [selected, setSelected] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fitSignal, setFitSignal] = useState(0);
  const [centerSignal, setCenterSignal] = useState(0);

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
        if (lastID) setSelected(nodeKey(attachmentRef(lastID)));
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

  const { engine, search } = useVimKeyboard(
    { index, positions, selected },
    {
      onSelect: setSelected,
      onCenter: () => setCenterSignal((n) => n + 1),
      onArrange: () => {
        void arrange();
      },
      onFit: fit,
      onClose: () => setSelected(null),
    },
  );

  const selectedTitle = useMemo(() => {
    if (!index || !selected) return null;
    const ref = parseNodeKey(selected);
    return ref.kind === "note"
      ? index.notes.get(ref.id)?.title ?? null
      : index.attachments.get(ref.id)?.filename ?? null;
  }, [index, selected]);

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
            onSelect={setSelected}
            onMove={(moves) => {
              void moveNodes(moves);
            }}
            onDropFiles={handleDrop}
            fitSignal={fitSignal}
            centerSignal={centerSignal}
          />
        ) : (
          <Box sx={{ flex: 1, display: "grid", placeItems: "center" }}>
            <CircularProgress size={28} />
          </Box>
        )}
        {index && (
          <NodeDrawer
            index={index}
            selected={selected}
            onClose={() => setSelected(null)}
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
      <StatusBar engine={engine} search={search} selectedTitle={selectedTitle} />
    </Box>
  );
}
