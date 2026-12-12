// Pure layout functions for the mind map. Both are deterministic over equal
// inputs and never mutate the caller's data.
//
//   - fallbackLayout: places only nodes that have no stored position. The
//     canvas uses it so a fresh DB renders immediately; stored (manual)
//     positions always win, and reading never writes.
//   - arrangeLayout: an explicit command. A radial tidy tree over part_of
//     edges (single root centred, children on outer rings, sectors split by
//     parent) with file nodes parked next to their anchor note. The client
//     persists the result as one bulk upsert, so an arrange is undoable as a
//     single operation.

import { nodeKey, type NodeRef } from "../model/graph";

export interface Vec {
  x: number;
  y: number;
}

export interface LayoutEdge {
  from: NodeRef;
  to: NodeRef;
  kind: string;
}

export interface LayoutInput {
  nodes: NodeRef[];
  edges: LayoutEdge[];
  /** Stored manual positions, keyed by nodeKey. */
  stored: Map<string, Vec>;
  /** Positions the user pinned; arrange must not move them. */
  pinned?: Map<string, Vec>;
  center?: Vec;
}

const RING = 240;
// Attachment ring: notes are 210px wide and file nodes 132px, so a small
// radius would overlap the anchor. 260 clears both and gives neighbouring
// files ~400px of separation at the default angle step.
const ATTACH_RADIUS = 260;
// Golden angle: successive points stay far apart without a grid.
const GOLDEN = Math.PI * (3 - Math.sqrt(5));

function spiralAt(center: Vec, index: number, offset = 0): Vec {
  const radius = RING * 0.55 * Math.sqrt(index + 1) + offset;
  const angle = index * GOLDEN;
  return { x: center.x + Math.cos(angle) * radius, y: center.y + Math.sin(angle) * radius };
}

function cellOf(p: Vec): string {
  return `${Math.round(p.x / 60)},${Math.round(p.y / 60)}`;
}

function sortNodes(nodes: NodeRef[]): NodeRef[] {
  return [...nodes].sort((a, b) => nodeKey(a).localeCompare(nodeKey(b)));
}

// arrangeSubtreeLayout lays out one selected subtree without wrecking its
// surroundings: the root stays at its position, descendants fan out in the
// wedge opposite the root's parent, and every node avoids foreign boxes
// (obstacles) and its already-placed siblings. If the wedge cannot be made
// collision-free, the whole subtree shifts minimally as one block.
export interface SubtreeRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface SubtreeArrangeInput {
  rootKey: string;
  rootPos: Vec;
  /** Parent position, when the root hangs under another note. */
  parentPos?: Vec | null;
  edges: LayoutEdge[];
  subtreeKeys: Set<string>;
  /** World boxes of every node outside the subtree. */
  obstacles: SubtreeRect[];
  sizeOf: (key: string) => { w: number; h: number };
  /** Pinned nodes inside the subtree; their positions are restored last. */
  pinned?: Map<string, Vec>;
}

export interface SubtreeArrangeResult {
  positions: Map<string, Vec>;
  /** True when the whole block had to move to avoid a collision. */
  shifted: boolean;
}

const SUBTREE_RADIUS = 240;
const COLLISION_MARGIN = 20;

export function arrangeSubtreeLayout(input: SubtreeArrangeInput): SubtreeArrangeResult {
  const { rootKey, rootPos, subtreeKeys, edges, obstacles, sizeOf } = input;

  const children = new Map<string, string[]>();
  const anchors = new Map<string, string>(); // attachment -> note in subtree
  for (const edge of edges) {
    if (edge.kind === "part_of" && edge.from.kind === "note" && edge.to.kind === "note") {
      const child = nodeKey(edge.from);
      const parent = nodeKey(edge.to);
      if (!subtreeKeys.has(child) || !subtreeKeys.has(parent)) continue;
      children.set(parent, [...(children.get(parent) ?? []), child]);
    }
    if (edge.kind === "attached_to" && edge.from.kind === "attachment" && edge.to.kind === "note") {
      const file = nodeKey(edge.from);
      const note = nodeKey(edge.to);
      if (subtreeKeys.has(file) && subtreeKeys.has(note) && !anchors.has(file)) {
        anchors.set(file, note);
      }
    }
  }
  for (const [parent, kids] of children) children.set(parent, [...kids].sort());

  const positions = new Map<string, Vec>();
  const placed: SubtreeRect[] = [];
  let unresolved = false;

  const boxAt = (key: string, pos: Vec): SubtreeRect => {
    const size = sizeOf(key);
    return { x: pos.x - size.w / 2, y: pos.y - size.h / 2, w: size.w, h: size.h };
  };

  const overlaps = (a: SubtreeRect, b: SubtreeRect): boolean =>
    a.x < b.x + b.w + COLLISION_MARGIN &&
    a.x + a.w + COLLISION_MARGIN > b.x &&
    a.y < b.y + b.h + COLLISION_MARGIN &&
    a.y + a.h + COLLISION_MARGIN > b.y;

  const free = (key: string, pos: Vec): boolean => {
    const box = boxAt(key, pos);
    return !obstacles.some((o) => overlaps(box, o)) && !placed.some((p) => overlaps(box, p));
  };

  // Try the nominal spot, then rotate/expand around the anchor until free.
  const resolve = (key: string, nominal: Vec, anchor: Vec): Vec => {
    if (free(key, nominal)) return nominal;
    const angle = Math.atan2(nominal.y - anchor.y, nominal.x - anchor.x);
    const radius = Math.hypot(nominal.x - anchor.x, nominal.y - anchor.y);
    for (const dr of [70, 140, 210, 280]) {
      for (const da of [0, 0.3, -0.3, 0.6, -0.6, 0.9, -0.9, 1.2, -1.2]) {
        const candidate = {
          x: anchor.x + Math.cos(angle + da) * (radius + dr),
          y: anchor.y + Math.sin(angle + da) * (radius + dr),
        };
        if (free(key, candidate)) return candidate;
      }
    }
    unresolved = true;
    return nominal;
  };

  const baseAngle = input.parentPos
    ? Math.atan2(rootPos.y - input.parentPos.y, rootPos.x - input.parentPos.x)
    : 0;
  const wedge = (Math.PI * 4) / 9; // 160° fan

  const place = (key: string, depth: number, a0: number, a1: number): void => {
    let pos = rootPos;
    if (depth > 0) {
      const angle = (a0 + a1) / 2;
      const nominal = {
        x: rootPos.x + Math.cos(angle) * SUBTREE_RADIUS * depth,
        y: rootPos.y + Math.sin(angle) * SUBTREE_RADIUS * depth,
      };
      const parentPos = positions.get(childrenParent(key)) ?? rootPos;
      pos = resolve(key, nominal, parentPos);
    }
    positions.set(key, pos);
    placed.push(boxAt(key, pos));

    const kids = children.get(key) ?? [];
    if (kids.length === 0) return;
    const span = (a1 - a0) / kids.length;
    const pad = Math.min(span * 0.1, 0.12);
    kids.forEach((kid, i) =>
      place(kid, depth + 1, a0 + i * span + pad, a0 + (i + 1) * span - pad),
    );
  };

  // Children know their parent through the tree; look it up for resolve().
  const parentOf = new Map<string, string>();
  for (const [parent, kids] of children) for (const kid of kids) parentOf.set(kid, parent);
  const childrenParent = (key: string): string => parentOf.get(key) ?? rootKey;

  const rootKids = children.get(rootKey) ?? [];
  positions.set(rootKey, rootPos);
  const rootBox = boxAt(rootKey, rootPos);
  placed.push(rootBox);
  // A root that already overlaps a foreign node forces the block to move.
  if (obstacles.some((o) => overlaps(rootBox, o))) unresolved = true;
  if (rootKids.length > 0) {
    const span = (wedge * 2) / rootKids.length;
    const pad = Math.min(span * 0.1, 0.12);
    rootKids.forEach((kid, i) =>
      place(
        kid,
        1,
        baseAngle - wedge + i * span + pad,
        baseAngle - wedge + (i + 1) * span - pad,
      ),
    );
  }

  // Attachment fan around their anchor, inside the same outward half-plane.
  let fileIndex = 0;
  for (const [file, note] of [...anchors.entries()].sort()) {
    const anchorPos = positions.get(note);
    if (!anchorPos) continue;
    const angle = baseAngle + (fileIndex - 0.5) * 0.9;
    fileIndex++;
    const nominal = {
      x: anchorPos.x + Math.cos(angle) * 200,
      y: anchorPos.y + Math.sin(angle) * 200,
    };
    const pos = resolve(file, nominal, anchorPos);
    positions.set(file, pos);
    placed.push(boxAt(file, pos));
  }

  let shifted = false;
  if (unresolved) {
    const boxes = [...positions].map(([key, pos]) => boxAt(key, pos));
    const fits = (dx: number, dy: number): boolean =>
      boxes.every((box) =>
        obstacles.every(
          (o) => !overlaps({ ...box, x: box.x + dx, y: box.y + dy }, o),
        ),
      );
    const offsets: [number, number][] = [];
    for (let ring = 1; ring <= 6; ring++) {
      const d = ring * 120;
      offsets.push([d, 0], [-d, 0], [0, d], [0, -d], [d, d], [-d, -d], [d, -d], [-d, d]);
    }
    for (const [dx, dy] of offsets) {
      if (fits(dx, dy)) {
        for (const pos of positions.values()) {
          pos.x += dx;
          pos.y += dy;
        }
        shifted = true;
        break;
      }
    }
  }

  // Pinned descendants keep their user-owned position even if the subtree
  // shifted around them.
  if (input.pinned) {
    for (const [key, pos] of input.pinned) {
      if (positions.has(key)) positions.set(key, { ...pos });
    }
  }

  return { positions, shifted };
}

// edge first in the index, then explicit links).
function attachmentAnchors(edges: LayoutEdge[]): Map<string, string> {
  const anchors = new Map<string, string>();
  for (const e of edges) {
    if (e.kind !== "attached_to") continue;
    if (e.from.kind !== "attachment" || e.to.kind !== "note") continue;
    const k = nodeKey(e.from);
    if (!anchors.has(k)) anchors.set(k, nodeKey(e.to));
  }
  return anchors;
}

export function fallbackLayout(input: LayoutInput): Map<string, Vec> {
  const center = input.center ?? { x: 0, y: 0 };
  const placed = new Map<string, Vec>();
  const occupied = new Set<string>();

  const put = (key: string, p: Vec): void => {
    placed.set(key, p);
    occupied.add(cellOf(p));
  };
  const free = (p: Vec): boolean => !occupied.has(cellOf(p));

  // 1. Manual positions are the source of truth.
  for (const n of sortNodes(input.nodes)) {
    const stored = input.stored.get(nodeKey(n));
    if (stored) put(nodeKey(n), stored);
  }

  // 2. Notes without a position spread outward from the centre.
  let spiral = 0;
  const placeSpiral = (key: string): void => {
    for (let tries = 0; tries < 512; tries++, spiral++) {
      const p = spiralAt(center, spiral);
      if (free(p)) {
        put(key, p);
        spiral++;
        return;
      }
    }
    put(key, center); // pathological; the canvas still renders something
  };

  for (const n of sortNodes(input.nodes)) {
    if (n.kind !== "note" || placed.has(nodeKey(n))) continue;
    placeSpiral(nodeKey(n));
  }

  // 3. File nodes park around their anchor note; orphans join the spiral.
  const anchors = attachmentAnchors(input.edges);
  const perAnchor = new Map<string, number>();
  for (const n of sortNodes(input.nodes)) {
    if (n.kind !== "attachment" || placed.has(nodeKey(n))) continue;
    const key = nodeKey(n);
    const anchorKey = anchors.get(key);
    const anchor = anchorKey ? placed.get(anchorKey) : undefined;
    if (!anchor || !anchorKey) {
      placeSpiral(key);
      continue;
    }
    const index = perAnchor.get(anchorKey) ?? 0;
    perAnchor.set(anchorKey, index + 1);
    const angle = 0.6 + index * 2.1;
    let p = {
      x: anchor.x + Math.cos(angle) * ATTACH_RADIUS,
      y: anchor.y + Math.sin(angle) * ATTACH_RADIUS,
    };
    // Nudge outward when a stored position already occupies the spot.
    for (let tries = 0; tries < 6 && !free(p); tries++) {
      const dx = p.x - anchor.x;
      const dy = p.y - anchor.y;
      p = { x: anchor.x + dx * 1.25, y: anchor.y + dy * 1.25 };
    }
    put(key, p);
  }

  return placed;
}

export function arrangeLayout(input: LayoutInput): Map<string, Vec> {
  const center = input.center ?? { x: 0, y: 0 };
  const placed = new Map<string, Vec>();

  const notes = sortNodes(input.nodes.filter((n) => n.kind === "note"));
  const noteKeys = new Set(notes.map(nodeKey));

  // Parent/child structure from part_of edges: from = child, to = parent.
  const children = new Map<string, string[]>();
  const hasParent = new Set<string>();
  for (const e of input.edges) {
    if (e.kind !== "part_of") continue;
    if (e.from.kind !== "note" || e.to.kind !== "note") continue;
    const child = nodeKey(e.from);
    const parent = nodeKey(e.to);
    if (!noteKeys.has(child) || !noteKeys.has(parent) || child === parent) continue;
    if (hasParent.has(child)) continue; // deterministic: first parent wins
    hasParent.add(child);
    children.set(parent, [...(children.get(parent) ?? []), child]);
  }
  for (const [parent, kids] of children) {
    children.set(parent, [...kids].sort());
  }

  const roots = notes.filter((n) => !hasParent.has(nodeKey(n))).map(nodeKey);
  const visited = new Set<string>();

  const place = (key: string, depth: number, a0: number, a1: number): void => {
    if (visited.has(key)) return;
    visited.add(key);
    const angle = (a0 + a1) / 2;
    let p: Vec;
    if (depth === 0 && roots.length === 1) {
      p = { ...center }; // a single root sits at the centre
    } else {
      const radius = RING * (0.8 + depth);
      p = { x: center.x + Math.cos(angle) * radius, y: center.y + Math.sin(angle) * radius };
    }
    placed.set(key, p);

    const kids = children.get(key) ?? [];
    if (kids.length === 0) return;
    const span = (a1 - a0) / kids.length;
    const pad = Math.min(span * 0.12, 0.18);
    kids.forEach((child, i) => {
      place(child, depth + 1, a0 + i * span + pad, a0 + (i + 1) * span - pad);
    });
  };

  const rootSpan = (Math.PI * 2) / Math.max(roots.length, 1);
  roots.forEach((root, i) => place(root, 0, i * rootSpan, (i + 1) * rootSpan));

  // Defensive: cycles or missing roots would otherwise leave nodes unplaced.
  let spiral = notes.length + 1;
  for (const n of notes) {
    const key = nodeKey(n);
    if (placed.has(key)) continue;
    placed.set(key, spiralAt(center, spiral++));
  }

  // File nodes: parked around their anchor note, fanned deterministically.
  const anchors = attachmentAnchors(input.edges);
  const perAnchor = new Map<string, number>();
  for (const n of sortNodes(input.nodes.filter((x) => x.kind === "attachment"))) {
    const key = nodeKey(n);
    const anchorKey = anchors.get(key);
    const anchor = anchorKey ? placed.get(anchorKey) : undefined;
    if (!anchor) {
      placed.set(key, spiralAt(center, spiral++));
      continue;
    }
    const index = perAnchor.get(anchorKey!) ?? 0;
    perAnchor.set(anchorKey!, index + 1);
    const angle = 0.4 + index * 1.9;
    placed.set(key, {
      x: anchor.x + Math.cos(angle) * ATTACH_RADIUS,
      y: anchor.y + Math.sin(angle) * ATTACH_RADIUS,
    });
  }

  // Pinned positions are user state: arrange must not move them.
  if (input.pinned) {
    for (const [key, pos] of input.pinned) {
      if (placed.has(key)) placed.set(key, { ...pos });
    }
  }

  return placed;
}

const NEAR_MIN_DISTANCE = 260;
const NEAR_RADII = [260, 340, 440, 560];

// placeNear returns a free deterministic slot around anchor. It is used when
// creating notes so a Tab child appears next to its parent instead of at the
// world origin.
export function placeNear(
  anchor: Vec,
  taken: Iterable<Vec>,
  startAngle = 0,
  minDistance = NEAR_MIN_DISTANCE,
): Vec {
  const others = [...taken];
  const free = (p: Vec) =>
    others.every((q) => Math.hypot(p.x - q.x, p.y - q.y) >= minDistance);
  for (const radius of NEAR_RADII) {
    for (let step = 0; step < 16; step++) {
      const angle = startAngle + (step * Math.PI) / 8;
      const p = {
        x: anchor.x + Math.cos(angle) * radius,
        y: anchor.y + Math.sin(angle) * radius,
      };
      if (free(p)) return p;
    }
  }
  return { x: anchor.x + minDistance, y: anchor.y };
}
