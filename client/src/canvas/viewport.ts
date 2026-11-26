// Viewport math for the free-form canvas. Screen space is CSS pixels; world
// space is where node positions live. All functions are pure so panning and
// zooming are unit-testable without a DOM.

export interface Vec {
  x: number;
  y: number;
}

export interface Viewport {
  x: number;
  y: number;
  zoom: number;
}

export const identityViewport: Viewport = { x: 0, y: 0, zoom: 1 };

export const MIN_ZOOM = 0.2;
export const MAX_ZOOM = 3;

export function worldToScreen(v: Viewport, p: Vec): Vec {
  return { x: p.x * v.zoom + v.x, y: p.y * v.zoom + v.y };
}

export function screenToWorld(v: Viewport, p: Vec): Vec {
  return { x: (p.x - v.x) / v.zoom, y: (p.y - v.y) / v.zoom };
}

export function panBy(v: Viewport, dx: number, dy: number): Viewport {
  return { ...v, x: v.x + dx, y: v.y + dy };
}

// zoomAt changes the zoom while keeping the world point under the cursor
// fixed — the interaction users expect from maps and design tools.
export function zoomAt(v: Viewport, screen: Vec, nextZoom: number): Viewport {
  const zoom = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, nextZoom));
  const world = screenToWorld(v, screen);
  return { zoom, x: screen.x - world.x * zoom, y: screen.y - world.y * zoom };
}

// fitViewport centres a bounding box in a viewport of the given CSS size.
export function fitViewport(
  bounds: { minX: number; minY: number; maxX: number; maxY: number },
  width: number,
  height: number,
  padding = 80,
): Viewport {
  const w = Math.max(bounds.maxX - bounds.minX, 1);
  const h = Math.max(bounds.maxY - bounds.minY, 1);
  const zoom = Math.min(
    MAX_ZOOM,
    Math.max(MIN_ZOOM, Math.min((width - padding * 2) / w, (height - padding * 2) / h)),
  );
  const cx = (bounds.minX + bounds.maxX) / 2;
  const cy = (bounds.minY + bounds.maxY) / 2;
  return { zoom, x: width / 2 - cx * zoom, y: height / 2 - cy * zoom };
}
