// Deterministic world-space layout for virtual detail children. Pseudo-
// children are allowed to overlap real nodes and each other and may extend
// beyond the viewport — the map can always pan/zoom — so this is a simple,
// stable two-sided layout rather than a collision solver.

import type { Vec } from "../canvas/viewport";
import type { DetailNode, DetailTree } from "./tree";

export interface DetailRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

const SECTION_X = 245;
const ITEM_X = 500;
const SECTION_GAP = 24;
const ITEM_GAP = 12;

function nodeBox(node: DetailNode): { w: number; h: number } {
  return { w: node.w, h: node.h };
}

function sideHeights(tree: DetailTree): { left: DetailNode[]; right: DetailNode[] } {
  const sections = tree.sections.map((section) => {
    const items = tree.items.filter((n) => n.parent === section.id);
    const itemsHeight = items.reduce((sum, item) => sum + nodeBox(item).h + ITEM_GAP, 0);
    const height = Math.max(nodeBox(section).h, itemsHeight) + SECTION_GAP;
    return { section, height };
  });

  // Greedy balancing by total height keeps multi-child sections from
  // pushing a whole side far off-screen. Ties follow deterministic order.
  const ordered = [...sections].sort(
    (a, b) => b.height - a.height || tree.sections.indexOf(a.section) - tree.sections.indexOf(b.section),
  );
  const left: typeof sections = [];
  const right: typeof sections = [];
  let leftH = 0;
  let rightH = 0;
  for (const entry of ordered) {
    if (leftH <= rightH) {
      left.push(entry);
      leftH += entry.height;
    } else {
      right.push(entry);
      rightH += entry.height;
    }
  }
  const order = (list: typeof sections) =>
    list.sort((a, b) => tree.sections.indexOf(a.section) - tree.sections.indexOf(b.section));
  return { left: order(left).map((e) => e.section), right: order(right).map((e) => e.section) };
}

export function layoutDetailTree(tree: DetailTree, rootPos: Vec): Map<string, DetailRect> {
  const out = new Map<string, DetailRect>();
  const { left, right } = sideHeights(tree);

  const placeSide = (sections: DetailNode[], side: -1 | 1) => {
    const bands = sections.map((section) => {
      const items = tree.items.filter((n) => n.parent === section.id);
      const itemHeight = items.reduce((sum, item) => sum + nodeBox(item).h + ITEM_GAP, 0);
      return {
        section,
        items,
        height: Math.max(nodeBox(section).h, itemHeight),
      };
    });
    const total =
      bands.reduce((sum, band) => sum + band.height, 0) +
      Math.max(0, bands.length - 1) * SECTION_GAP;
    let cursor = rootPos.y - total / 2;

    for (const band of bands) {
      const bandCenter = cursor + band.height / 2;
      const sectionSize = nodeBox(band.section);
      out.set(band.section.id, {
        x: rootPos.x + side * SECTION_X,
        y: bandCenter,
        w: sectionSize.w,
        h: sectionSize.h,
      });

      const itemsHeight = band.items.reduce(
        (sum, item) => sum + nodeBox(item).h + ITEM_GAP,
        0,
      ) - (band.items.length > 0 ? ITEM_GAP : 0);
      let itemCursor = bandCenter - itemsHeight / 2;
      for (const item of band.items) {
        const size = nodeBox(item);
        out.set(item.id, {
          x: rootPos.x + side * ITEM_X,
          y: itemCursor + size.h / 2,
          w: size.w,
          h: size.h,
        });
        itemCursor += size.h + ITEM_GAP;
      }
      cursor += band.height + SECTION_GAP;
    }
  };

  placeSide(left, -1);
  placeSide(right, 1);
  return out;
}
