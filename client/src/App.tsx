import { useCallback, useEffect, useMemo, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import CircularProgress from "@mui/material/CircularProgress";
import { api } from "./api/client";
import type { GraphSnapshot } from "./api/types";
import { CanvasView } from "./canvas/CanvasView";
import { useAppKeyboard } from "./keyboard/useAppKeyboard";
import { arrangeLayout, fallbackLayout } from "./layout/layout";
import type { Vec } from "./canvas/viewport";
import { buildIndex, nodeKey, parseNodeKey, type NodeRef } from "./model/graph";
import { AppToolbar } from "./ui/AppToolbar";
import { NodeDrawer } from "./ui/NodeDrawer";

export default function App() {
  const [snapshot, setSnapshot] = useState<GraphSnapshot | null>(null);
  const [positions, setPositions] = useState<Map<string, Vec>>(new Map());
  const [selected, setSelected] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fitSignal, setFitSignal] = useState(0);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const snap = await api.snapshot();
      const index = buildIndex(snap);
      setSnapshot(snap);
      // Stored positions win; the rest get a deterministic radial fallback.
      setPositions(fallbackLayout({ nodes: index.nodes, edges: index.edges, stored: index.stored }));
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

  useAppKeyboard({
    onEscape: () => setSelected(null),
    onArrange: () => {
      void arrange();
    },
    onFit: fit,
  });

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
            fitSignal={fitSignal}
          />
        ) : (
          <Box sx={{ flex: 1, display: "grid", placeItems: "center" }}>
            <CircularProgress size={28} />
          </Box>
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
      {index && <NodeDrawer index={index} selected={selected} onClose={() => setSelected(null)} />}
    </Box>
  );
}
