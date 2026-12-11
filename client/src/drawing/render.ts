import type { DrawingDocument, Stroke } from "./types";

// Deterministic renderer for the editable stroke document. The saved PNG and
// the on-screen preview both use this so they cannot drift.
export function paintDrawing(ctx: CanvasRenderingContext2D, doc: DrawingDocument): void {
  ctx.save();
  ctx.clearRect(0, 0, doc.width, doc.height);
  ctx.fillStyle = doc.background ?? "#ffffff";
  ctx.fillRect(0, 0, doc.width, doc.height);
  for (const stroke of doc.strokes) {
    paintStroke(ctx, stroke);
  }
  ctx.restore();
}

function paintStroke(ctx: CanvasRenderingContext2D, stroke: Stroke): void {
  if (stroke.points.length === 0) return;
  ctx.save();
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  ctx.strokeStyle = stroke.mode === "eraser" ? "#ffffff" : stroke.color;
  ctx.fillStyle = ctx.strokeStyle;
  ctx.lineWidth = stroke.size;
  ctx.globalAlpha = stroke.mode === "marker" ? 0.35 : 1;
  if (stroke.points.length === 1) {
    const p = stroke.points[0];
    ctx.beginPath();
    ctx.arc(p.x, p.y, stroke.size / 2, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();
    return;
  }
  ctx.beginPath();
  ctx.moveTo(stroke.points[0].x, stroke.points[0].y);
  for (let i = 1; i < stroke.points.length; i++) {
    ctx.lineTo(stroke.points[i].x, stroke.points[i].y);
  }
  ctx.stroke();
  ctx.restore();
}

export function renderDrawingToCanvas(doc: DrawingDocument): HTMLCanvasElement {
  const canvas = document.createElement("canvas");
  canvas.width = doc.width;
  canvas.height = doc.height;
  const ctx = canvas.getContext("2d");
  if (ctx) paintDrawing(ctx, doc);
  return canvas;
}

export function drawingToBlob(doc: DrawingDocument): Promise<Blob> {
  const canvas = renderDrawingToCanvas(doc);
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error("Could not render the drawing."));
    }, "image/png");
  });
}
