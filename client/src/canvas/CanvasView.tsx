import { useEffect, useMemo, useRef, useState } from "react";
import type { DragEvent as ReactDragEvent, MouseEvent as ReactMouseEvent, PointerEvent as ReactPointerEvent } from "react";
import { api } from "../api/client";
import type { GraphIndex, NodeRef } from "../model/graph";
import { nodeKey, parseNodeKey } from "../model/graph";
import { cachedThumbnail, loadThumbnail } from "../thumbnails/cache";
import { thumbnailRequestsInBounds } from "./lazyThumbnails";
import { wikiCanvasEdges } from "./wikiEdges";
import type { MdLayout } from "../markdown/layout";
import { ensureVisible } from "../keyboard/navigate";
import {
  drawGraph,
  FILE_H,
  FILE_W,
  NOTE_H,
  NOTE_W,
  visibleWorldBounds,
  type Rect,
} from "./renderer";
import { panBy, screenToWorld, zoomAt, type Vec, type Viewport } from "./viewport";

interface Props {
  index: GraphIndex;
  positions: Map<string, Vec>;
  viewport: Viewport;
  onViewportChange: (viewport: Viewport) => void;
  onResize: (size: { w: number; h: number }) => void;
  selected: string | null;
  /** Width covered by the chat overlay (right side). */
  rightInset: number;
  /** Visual-mode selection (includes the primary when selected). */
  selectedKeys: Set<string>;
  /** Node keys whose position is pinned against arrange. */
  pinned: Set<string>;
  onSelect: (key: string | null) => void;
  /** Click (not drag) on empty canvas: close details + clear selection. */
  onBackgroundClick: () => void;
  onMove: (moves: { ref: NodeRef; pos: Vec }[]) => void;
  /** Double-click on a node toggles its detail pseudo-children. */
  onTogglePanel: (key: string) => void;
  /** Files dropped on the canvas; ref is the node under the cursor, if any. */
  onDropFiles: (ref: NodeRef | null, files: File[]) => void;
  /** Ctrl/Cmd + left click: hand world coordinates to the chat composer. */
  onMapPoint?: (world: Vec) => void;
}

type Drag =
  | { mode: "pan"; start: Vec; viewport: Viewport; moved: boolean }
  | {
      mode: "node";
      key: string;
      keys: string[];
      startWorld: Vec;
      startPositions: Map<string, Vec>;
      moved: boolean;
    };

// CanvasView owns pan/zoom and pointer interaction; the renderer owns pixels.
// Positions arrive already resolved (stored + deterministic fallback) — this
// component never invents coordinates, only drag deltas.
export function CanvasView({
  index,
  positions,
  viewport,
  onViewportChange,
  onResize,
  selected,
  rightInset,
  selectedKeys,
  pinned,
  onSelect,
  onBackgroundClick,
  onMove,
  onTogglePanel,
  onDropFiles,
  onMapPoint,
}: Props) {
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const boxesRef = useRef<Rect[]>([]);
  const dragRef = useRef<Drag | null>(null);
  const centeredRef = useRef(false);
  const layoutCacheRef = useRef<Map<string, MdLayout>>(new Map());

  const [size, setSize] = useState({ w: 0, h: 0 });
  const [hover, setHover] = useState<string | null>(null);
  const [dragPos, setDragPos] = useState<Map<string, Vec> | null>(null);
  const [dragging, setDragging] = useState(false);
  const [dragOver, setDragOver] = useState(false);
  const [thumbVersion, setThumbVersion] = useState(0);

  // Latest values for imperative effects without re-registering them.
  const positionsRef = useRef(positions);
  positionsRef.current = positions;
  const viewportRef = useRef(viewport);
  viewportRef.current = viewport;
  const sizeRef = useRef(size);
  sizeRef.current = size;
  const onViewportRef = useRef(onViewportChange);
  onViewportRef.current = onViewportChange;
  const onResizeRef = useRef(onResize);
  onResizeRef.current = onResize;

  useEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const observer = new ResizeObserver((entries) => {
      const box = entries[0]?.contentRect;
      if (box) {
        const next = { w: Math.max(1, Math.round(box.width)), h: Math.max(1, Math.round(box.height)) };
        setSize(next);
        onResizeRef.current(next);
      }
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  // First layout: put the world origin in the middle of the viewport.
  useEffect(() => {
    if (!centeredRef.current && size.w > 0) {
      centeredRef.current = true;
      onViewportRef.current({ x: size.w / 2, y: size.h / 2, zoom: viewportRef.current.zoom });
    }
  }, [size]);

  const effective = useMemo(() => {
    if (!dragPos || dragPos.size === 0) return positions;
    const next = new Map(positions);
    for (const [key, pos] of dragPos) next.set(key, pos);
    return next;
  }, [positions, dragPos]);

  const wikiEdges = useMemo(() => wikiCanvasEdges(index), [index]);

  // Lazy thumbnails: only fetch/decode attachments whose cards are near the
  // viewport. Loading every attachment up front stalls large maps; as the
  // camera pans, newly visible cards request their thumbnail and repaint.
  useEffect(() => {
    if (size.w === 0 || size.h === 0) return;
    let alive = true;
    const bounds = visibleWorldBounds(viewport, size.w, size.h, 128);
    const requests = thumbnailRequestsInBounds(
      index,
      effective,
      bounds,
      FILE_W,
      FILE_H,
      (id) => api.previewURL(id),
      (id) => api.attachmentURL(id),
    );
    for (const req of requests) {
      if (cachedThumbnail(req.storageKey)) continue;
      void loadThumbnail(req.storageKey, req.url).then((canvas) => {
        if (alive && canvas) setThumbVersion((v) => v + 1);
      });
    }
    return () => {
      alive = false;
    };
  }, [index, effective, viewport, size]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || size.w === 0) return;
    const dpr = window.devicePixelRatio || 1;
    const pixelW = Math.round(size.w * dpr);
    const pixelH = Math.round(size.h * dpr);
    if (canvas.width !== pixelW) canvas.width = pixelW;
    if (canvas.height !== pixelH) canvas.height = pixelH;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const nodes = index.nodes.map((ref) => {
      const key = nodeKey(ref);
      const attachment = ref.kind === "attachment" ? index.attachments.get(ref.id) : undefined;
      return {
        key,
        ref,
        pos: effective.get(key) ?? { x: 0, y: 0 },
        note: ref.kind === "note" ? index.notes.get(ref.id) : undefined,
        attachment,
        thumbnail: attachment
          ? cachedThumbnail(attachment.preview_key ?? attachment.storage_key) ?? null
          : null,
      };
    });

    boxesRef.current = drawGraph({
      ctx,
      width: size.w,
      height: size.h,
      dpr,
      viewport,
      nodes,
      edges: index.edges,
      wikiEdges,
      selected,
      selection: selectedKeys,
      hovered: hover,
      pinned,
      layoutCache: layoutCacheRef.current,
    });
  }, [index, effective, wikiEdges, viewport, size, selected, selectedKeys, hover, thumbVersion, pinned]);

  // Keep the keyboard selection on screen; the camera is owned by the parent
  // and only nudged here when the selection would leave the viewport.
  useEffect(() => {
    if (!selected) return;
    const pos = positionsRef.current.get(selected);
    if (!pos) return;
    const ref = parseNodeKey(selected);
    const note = ref.kind === "note" ? index.notes.get(ref.id) : undefined;
    const w = ref.kind === "note" ? NOTE_W : FILE_W;
    // Tall markdown bodies can exceed the base height; use a conservative box.
    const h = ref.kind === "note" ? (note?.body?.trim() ? 220 : NOTE_H) : FILE_H;
    const next = ensureVisible(
      { x: pos.x - w / 2, y: pos.y - h / 2, w, h },
      viewportRef.current,
      sizeRef.current,
      48,
      rightInset,
    );
    if (next) onViewportRef.current(next);
  }, [selected, rightInset, index]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    // Native listener: React's wheel handlers are passive, and zoom must
    // preventDefault to keep the page from scrolling.
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = canvas.getBoundingClientRect();
      const point = { x: e.clientX - rect.left, y: e.clientY - rect.top };
      const factor = Math.exp(-e.deltaY * 0.0015);
      onViewportRef.current(zoomAt(viewportRef.current, point, viewportRef.current.zoom * factor));
    };
    canvas.addEventListener("wheel", onWheel, { passive: false });
    return () => canvas.removeEventListener("wheel", onWheel);
  }, []);

  const localPoint = (e: ReactPointerEvent<HTMLCanvasElement>): Vec => {
    const rect = e.currentTarget.getBoundingClientRect();
    return { x: e.clientX - rect.left, y: e.clientY - rect.top };
  };

  const pointFromEvent = (e: { clientX: number; clientY: number }): Vec => {
    const rect = canvasRef.current?.getBoundingClientRect();
    if (!rect) return { x: 0, y: 0 };
    return { x: e.clientX - rect.left, y: e.clientY - rect.top };
  };

  const hitTest = (world: Vec): Rect | null => {
    const boxes = boxesRef.current;
    for (let i = boxes.length - 1; i >= 0; i--) {
      const b = boxes[i];
      if (world.x >= b.x && world.x <= b.x + b.w && world.y >= b.y && world.y <= b.y + b.h) {
        return b;
      }
    }
    return null;
  };

  const onPointerDown = (e: ReactPointerEvent<HTMLCanvasElement>) => {
    const screen = localPoint(e);
    const world = screenToWorld(viewport, screen);
    // Ctrl/Cmd + primary click captures a world point for the chat without
    // selecting, dragging or panning the map.
    if (e.button === 0 && (e.ctrlKey || e.metaKey) && onMapPoint) {
      e.preventDefault();
      e.stopPropagation();
      onMapPoint(world);
      return;
    }
    const hit = hitTest(world);
    e.currentTarget.setPointerCapture(e.pointerId);
    if (hit) {
      // Dragging any node of a multi-selection moves the whole selection;
      // clicking an unselected node replaces the selection with that node.
      const keys =
        selectedKeys.size > 1 && selectedKeys.has(hit.key) ? [...selectedKeys] : [hit.key];
      if (keys.length === 1) onSelect(hit.key);
      const startPositions = new Map<string, Vec>();
      for (const key of keys) startPositions.set(key, effective.get(key) ?? world);
      dragRef.current = {
        mode: "node",
        key: hit.key,
        keys,
        startWorld: world,
        startPositions,
        moved: false,
      };
    } else {
      dragRef.current = { mode: "pan", start: screen, viewport, moved: false };
      // Selection survives a background drag: only a click clears it.
    }
  };

  const onDoubleClick = (e: ReactMouseEvent<HTMLCanvasElement>) => {
    const world = screenToWorld(viewport, pointFromEvent(e));
    const hit = hitTest(world);
    if (hit) onTogglePanel(hit.key);
  };

  const onPointerMove = (e: ReactPointerEvent<HTMLCanvasElement>) => {
    const screen = localPoint(e);
    const world = screenToWorld(viewport, screen);
    const drag = dragRef.current;
    if (!drag) {
      setHover(hitTest(world)?.key ?? null);
      return;
    }
    if (drag.mode === "pan") {
      const dx = screen.x - drag.start.x;
      const dy = screen.y - drag.start.y;
      if (!drag.moved && Math.hypot(dx, dy) > 3) drag.moved = true;
      if (drag.moved) {
        onViewportRef.current(panBy(drag.viewport, dx, dy));
      }
      return;
    }
    const dx = world.x - drag.startWorld.x;
    const dy = world.y - drag.startWorld.y;
    if (!drag.moved && Math.hypot(dx, dy) > 3) {
      drag.moved = true;
      setDragging(true);
    }
    if (drag.moved) {
      const next = new Map<string, Vec>();
      for (const [key, pos] of drag.startPositions) {
        next.set(key, { x: pos.x + dx, y: pos.y + dy });
      }
      setDragPos(next);
    }
  };

  const onPointerUp = (e: ReactPointerEvent<HTMLCanvasElement>) => {
    const drag = dragRef.current;
    dragRef.current = null;
    setDragging(false);
    if (drag?.mode === "node" && drag.moved) {
      const world = screenToWorld(viewport, localPoint(e));
      const dx = world.x - drag.startWorld.x;
      const dy = world.y - drag.startWorld.y;
      const moves = [...drag.startPositions].map(([key, pos]) => ({
        ref: parseNodeKey(key),
        pos: { x: pos.x + dx, y: pos.y + dy },
      }));
      setDragPos(null);
      onMove(moves);
    } else if (drag?.mode === "pan" && !drag.moved) {
      setDragPos(null);
      onBackgroundClick();
    } else {
      setDragPos(null);
    }
  };

  // Drag-and-drop upload: files are accepted by the node under the cursor.
  // The caller decides what a valid target is (only notes own attachments).
  const isFileDrag = (e: ReactDragEvent<HTMLDivElement>): boolean =>
    e.dataTransfer.types.includes("Files");

  const onDragOver = (e: ReactDragEvent<HTMLDivElement>) => {
    if (!isFileDrag(e)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    setDragOver(true);
    const world = screenToWorld(viewport, pointFromEvent(e));
    setHover(hitTest(world)?.key ?? null);
  };

  const onDragLeave = (e: ReactDragEvent<HTMLDivElement>) => {
    if (e.currentTarget.contains(e.relatedTarget as Node | null)) return;
    setDragOver(false);
    setHover(null);
  };

  const onDrop = (e: ReactDragEvent<HTMLDivElement>) => {
    if (!isFileDrag(e)) return;
    e.preventDefault();
    setDragOver(false);
    setHover(null);
    const world = screenToWorld(viewport, pointFromEvent(e));
    const hit = hitTest(world);
    onDropFiles(hit ? parseNodeKey(hit.key) : null, [...e.dataTransfer.files]);
  };

  return (
    <div
      ref={wrapRef}
      data-testid="map-drop"
      style={{ position: "relative", flex: 1, minHeight: 0, overflow: "hidden" }}
      onDragOver={onDragOver}
      onDragLeave={onDragLeave}
      onDrop={onDrop}
    >
      <canvas
        ref={canvasRef}
        data-testid="map"
        data-camera-x={viewport.x}
        data-camera-y={viewport.y}
        data-zoom={viewport.zoom}
        style={{
          display: "block",
          width: "100%",
          height: "100%",
          touchAction: "none",
          cursor: dragging ? "grabbing" : hover ? "pointer" : "grab",
        }}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerUp}
        onPointerLeave={() => setHover(null)}
        onDoubleClick={onDoubleClick}
        onContextMenu={(e) => {
          if (e.ctrlKey || e.metaKey) e.preventDefault();
        }}
      />
      {dragOver && (
        <div
          style={{
            position: "absolute",
            inset: 6,
            border: "2px dashed #7aa2f7",
            borderRadius: 12,
            opacity: 0.55,
            pointerEvents: "none",
          }}
        />
      )}
    </div>
  );
}
