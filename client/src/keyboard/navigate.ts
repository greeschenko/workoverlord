// Spatial navigation over the canvas: nearest node in a direction (Vim's
// hjkl), root traversal for gg/G, and viewport helpers for keeping the
// selection visible. Pure math, no React and no DOM.

import { nodeKey, type GraphIndex } from "../model/graph";
import { worldToScreen, type Vec, type Viewport } from "../canvas/viewport";

export type Direction = "h" | "j" | "k" | "l";

export interface NavNode {
  key: string;
  x: number;
  y: number;
  /** Optional: absent means "note". Attachments only matter for root selection. */
  kind?: "note" | "attachment";
}

// Screen coordinates: y grows downwards, so j is +y.
const VECTORS: Record<Direction, readonly [number, number]> = {
  h: [-1, 0],
  j: [0, 1],
  k: [0, -1],
  l: [1, 0],
};

// Sideways drift is penalised so a node directly to the right beats a closer
// one diagonally below-right — the "straight line" intuition of hjkl.
const DRIFT_WEIGHT = 1.5;

export function nextInDirection(nodes: NavNode[], fromKey: string, dir: Direction): string | null {
  const from = nodes.find((n) => n.key === fromKey);
  if (!from) return null;
  const [dx, dy] = VECTORS[dir];

  let best: string | null = null;
  let bestScore = Infinity;
  for (const node of nodes) {
    if (node.key === fromKey) continue;
    const vx = node.x - from.x;
    const vy = node.y - from.y;
    const projection = vx * dx + vy * dy;
    if (projection <= 0) continue; // behind the cursor
    const drift = Math.abs(vx * dy - vy * dx);
    const score = projection + drift * DRIFT_WEIGHT;
    if (score < bestScore - 1e-9 || (Math.abs(score - bestScore) <= 1e-9 && best !== null && node.key < best)) {
      best = node.key;
      bestScore = score;
    }
  }
  return best;
}

export function navNodes(index: GraphIndex, positions: Map<string, Vec>): NavNode[] {
  const out: NavNode[] = [];
  for (const ref of index.nodes) {
    const key = nodeKey(ref);
    const pos = positions.get(key);
    if (pos) out.push({ key, x: pos.x, y: pos.y, kind: ref.kind });
  }
  return out;
}

// initialNodeKey picks where the very first hjkl lands when nothing is
// selected. On large maps the globally-first root can be far off-screen, so
// prefer the visible node nearest the centre of the area not covered by the
// detail panel. When nothing is visible, fall back to the globally nearest
// node to that centre (still better than a corner of the map).
export function initialNodeKey(
  index: GraphIndex,
  positions: Map<string, Vec>,
  viewport: Viewport,
  size: { w: number; h: number },
  rightInset = 0,
): string | null {
  const nodes = navNodes(index, positions);
  if (nodes.length === 0) return null;

  const visibleWidth = Math.max(1, size.w - rightInset);
  const centre = { x: visibleWidth / 2, y: size.h / 2 };
  const screen = new Map(nodes.map((n) => [n.key, worldToScreen(viewport, n)] as const));
  const isVisible = (n: NavNode): boolean => {
    const p = screen.get(n.key)!;
    return p.x >= 0 && p.x <= visibleWidth && p.y >= 0 && p.y <= size.h;
  };

  const visible = nodes.filter(isVisible);
  const notes = visible.filter((n) => n.kind !== "attachment");
  const pool = notes.length > 0 ? notes : visible;
  const candidates = pool.length > 0 ? pool : nodes.filter((n) => n.kind !== "attachment");
  const finalPool = candidates.length > 0 ? candidates : nodes;

  let best = finalPool[0];
  let bestScore = Infinity;
  for (const node of finalPool) {
    const p = screen.get(node.key)!;
    const score = (p.x - centre.x) ** 2 + (p.y - centre.y) ** 2;
    if (score < bestScore || (score === bestScore && node.key < best.key)) {
      best = node;
      bestScore = score;
    }
  }
  return best.key;
}

// rootNodeKeys returns the notes with no part_of parent, ordered top-left
// first (y, then x, then key) — the order gg/G traverse. If every note has a
// parent (a cycle), all nodes are used so navigation never dead-ends.
export function rootNodeKeys(index: GraphIndex, positions: Map<string, Vec>): string[] {
  const children = new Set<string>();
  for (const edge of index.edges) {
    if (edge.kind !== "part_of") continue;
    if (edge.from.kind !== "note" || edge.to.kind !== "note") continue;
    children.add(nodeKey(edge.from));
  }

  const nodes = navNodes(index, positions);
  const notes = nodes.filter((n) => n.kind !== "attachment");
  const roots = notes.filter((n) => !children.has(n.key));
  const pool = roots.length > 0 ? roots : nodes;

  return pool
    .slice()
    .sort((a, b) => (a.y === b.y ? (a.x === b.x ? a.key.localeCompare(b.key) : a.x - b.x) : a.y - b.y))
    .map((n) => n.key);
}

// ensureVisible shifts the viewport just enough to bring a node box inside the
// screen with a margin; nil means it is already comfortably visible.
export function ensureVisible(
  box: { x: number; y: number; w: number; h: number },
  viewport: Viewport,
  size: { w: number; h: number },
  margin = 48,
  rightInset = 0,
): Viewport | null {
  const topLeft = worldToScreen(viewport, { x: box.x, y: box.y });
  const bottomRight = worldToScreen(viewport, { x: box.x + box.w, y: box.y + box.h });

  let dx = 0;
  let dy = 0;
  if (topLeft.x < margin) dx = margin - topLeft.x;
  else if (bottomRight.x > size.w - margin - rightInset) {
    dx = size.w - margin - rightInset - bottomRight.x;
  }
  if (topLeft.y < margin) dy = margin - topLeft.y;
  else if (bottomRight.y > size.h - margin) dy = size.h - margin - bottomRight.y;

  if (dx === 0 && dy === 0) return null;
  return { ...viewport, x: viewport.x + dx, y: viewport.y + dy };
}

export function centerOn(point: Vec, zoom: number, size: { w: number; h: number }): Viewport {
  return { zoom, x: size.w / 2 - point.x * zoom, y: size.h / 2 - point.y * zoom };
}
