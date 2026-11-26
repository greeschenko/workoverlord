import { describe, expect, test } from "vitest";
import { identityViewport, screenToWorld, worldToScreen, zoomAt } from "./viewport";

describe("viewport", () => {
  test("screen/world roundtrip", () => {
    const v = { x: 120, y: -40, zoom: 1.75 };
    const world = { x: 37.5, y: -12.25 };
    const back = screenToWorld(v, worldToScreen(v, world));
    expect(back.x).toBeCloseTo(world.x);
    expect(back.y).toBeCloseTo(world.y);
  });

  test("panning shifts the world point under a screen point", () => {
    const v = { ...identityViewport, x: 10, y: 20 };
    expect(worldToScreen(v, { x: 0, y: 0 })).toEqual({ x: 10, y: 20 });
  });

  test("zoomAt keeps the world point under the cursor fixed", () => {
    const v = { x: 50, y: 30, zoom: 1 };
    const cursor = { x: 300, y: 200 };
    const before = screenToWorld(v, cursor);
    const zoomed = zoomAt(v, cursor, 2);
    const after = screenToWorld(zoomed, cursor);
    expect(after.x).toBeCloseTo(before.x);
    expect(after.y).toBeCloseTo(before.y);
    expect(zoomed.zoom).toBe(2);
  });

  test("zoom clamps to the allowed range", () => {
    const v = identityViewport;
    expect(zoomAt(v, { x: 0, y: 0 }, 100).zoom).toBeLessThanOrEqual(3);
    expect(zoomAt(v, { x: 0, y: 0 }, 0.001).zoom).toBeGreaterThanOrEqual(0.2);
  });
});
