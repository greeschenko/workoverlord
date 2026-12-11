export type StrokeMode = "pen" | "marker" | "eraser";

export interface StrokePoint {
  x: number;
  y: number;
}

/** One continuous pointer gesture. Coordinates use the fixed drawing canvas. */
export interface Stroke {
  mode: StrokeMode;
  color: string;
  size: number;
  points: StrokePoint[];
}

/** Editable source of truth; the PNG is a rendered preview for the map. */
export interface DrawingDocument {
  version: 1;
  width: number;
  height: number;
  background?: string;
  strokes: Stroke[];
}

export const DRAWING_WIDTH = 1200;
export const DRAWING_HEIGHT = 900;

export function emptyDrawing(): DrawingDocument {
  return {
    version: 1,
    width: DRAWING_WIDTH,
    height: DRAWING_HEIGHT,
    background: "#ffffff",
    strokes: [],
  };
}
