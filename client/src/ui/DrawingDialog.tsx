import { useEffect, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import IconButton from "@mui/material/IconButton";
import ToggleButton from "@mui/material/ToggleButton";
import ToggleButtonGroup from "@mui/material/ToggleButtonGroup";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import ClearIcon from "@mui/icons-material/Clear";
import RedoIcon from "@mui/icons-material/Redo";
import UndoIcon from "@mui/icons-material/Undo";
import { api } from "../api/client";
import type { Attachment } from "../api/types";
import { paintDrawing, drawingToBlob } from "../drawing/render";
import {
  emptyDrawing,
  type DrawingDocument,
  type Stroke,
  type StrokeMode,
} from "../drawing/types";

interface Props {
  open: boolean;
  noteID: string | null;
  /** Existing drawing to edit; null creates a new one. */
  attachment: Attachment | null;
  onSaved: (attachment: Attachment) => void;
  onClose: () => void;
}

const COLORS = ["#111827", "#ef4444", "#f59e0b", "#22c55e", "#3b82f6", "#8b5cf6", "#ec4899", "#ffffff"];
const SIZES = [2, 4, 8, 14, 24, 36];

// Google-Keep-style drawing pad. Strokes are the source of truth; the PNG is
// rendered from them on save and used by the canvas/detail preview.
export function DrawingDialog({ open, noteID, attachment, onSaved, onClose }: Props) {
  const [doc, setDoc] = useState<DrawingDocument>(emptyDrawing);
  const [tool, setTool] = useState<StrokeMode>("pen");
  const [color, setColor] = useState(COLORS[0]);
  const [size, setSize] = useState(SIZES[2]);
  const [undoStack, setUndoStack] = useState<Stroke[][]>([]);
  const [redoStack, setRedoStack] = useState<Stroke[][]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const docRef = useRef(doc);
  docRef.current = doc;
  const live = useRef<Stroke | null>(null);
  const beforeStroke = useRef<Stroke[]>([]);

  useEffect(() => {
    if (!open) return;
    setDoc(emptyDrawing());
    setUndoStack([]);
    setRedoStack([]);
    setError(null);
    setTool("pen");
    setColor(COLORS[0]);
    setSize(SIZES[2]);
    if (!attachment) return;
    let alive = true;
    setLoading(true);
    api
      .drawingSource(attachment.id)
      .then((source) => {
        if (alive) setDoc(source);
      })
      .catch((err) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [open, attachment?.id]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (ctx) paintDrawing(ctx, doc);
  }, [doc, open]);

  const pointOf = (event: React.PointerEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current;
    if (!canvas) return { x: 0, y: 0 };
    const rect = canvas.getBoundingClientRect();
    return {
      x: ((event.clientX - rect.left) / rect.width) * doc.width,
      y: ((event.clientY - rect.top) / rect.height) * doc.height,
    };
  };

  const startStroke = (event: React.PointerEvent<HTMLCanvasElement>) => {
    if (busy || loading) return;
    event.preventDefault();
    event.currentTarget.setPointerCapture(event.pointerId);
    const stroke: Stroke = {
      mode: tool,
      color,
      size,
      points: [pointOf(event)],
    };
    beforeStroke.current = docRef.current.strokes;
    live.current = stroke;
    const next = { ...docRef.current, strokes: [...docRef.current.strokes, stroke] };
    docRef.current = next;
    setDoc(next);
  };

  const moveStroke = (event: React.PointerEvent<HTMLCanvasElement>) => {
    const stroke = live.current;
    if (!stroke) return;
    event.preventDefault();
    const point = pointOf(event);
    const updated: Stroke = { ...stroke, points: [...stroke.points, point] };
    live.current = updated;
    const strokes = docRef.current.strokes.slice(0, -1);
    const next = { ...docRef.current, strokes: [...strokes, updated] };
    docRef.current = next;
    setDoc(next);
  };

  const endStroke = (event: React.PointerEvent<HTMLCanvasElement>) => {
    if (!live.current) return;
    event.preventDefault();
    live.current = null;
    setUndoStack((stack) => [...stack, beforeStroke.current]);
    setRedoStack([]);
  };

  const undo = () => {
    if (undoStack.length === 0) return;
    const previous = undoStack[undoStack.length - 1];
    setUndoStack(undoStack.slice(0, -1));
    setRedoStack((stack) => [...stack, docRef.current.strokes]);
    setDoc((current) => ({ ...current, strokes: previous }));
  };

  const redo = () => {
    if (redoStack.length === 0) return;
    const next = redoStack[redoStack.length - 1];
    setRedoStack(redoStack.slice(0, -1));
    setUndoStack((stack) => [...stack, docRef.current.strokes]);
    setDoc((current) => ({ ...current, strokes: next }));
  };

  const clear = () => {
    if (docRef.current.strokes.length === 0) return;
    setUndoStack((stack) => [...stack, docRef.current.strokes]);
    setRedoStack([]);
    setDoc((current) => ({ ...current, strokes: [] }));
  };

  const save = async () => {
    if (!noteID || doc.strokes.length === 0) return;
    setBusy(true);
    setError(null);
    try {
      const blob = await drawingToBlob(doc);
      const saved = attachment
        ? await api.updateDrawing(attachment.id, blob, doc)
        : await api.createDrawing(noteID, blob, doc);
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onClose={busy ? undefined : onClose} fullWidth maxWidth="md" data-testid="drawing-dialog">
      <DialogTitle>{attachment ? "Edit drawing" : "New drawing"}</DialogTitle>
      <DialogContent dividers>
        <Box sx={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 1, mb: 1.5 }}>
          <ToggleButtonGroup
            size="small"
            exclusive
            value={tool}
            onChange={(_, next: StrokeMode | null) => next && setTool(next)}
          >
            <ToggleButton value="pen" data-testid="drawing-pen">Pen</ToggleButton>
            <ToggleButton value="marker" data-testid="drawing-marker">Marker</ToggleButton>
            <ToggleButton value="eraser" data-testid="drawing-eraser">Eraser</ToggleButton>
          </ToggleButtonGroup>
          <Box sx={{ display: "flex", gap: 0.5, ml: 1 }}>
            {COLORS.map((swatch) => (
              <Box
                key={swatch}
                component="button"
                type="button"
                aria-label={`color ${swatch}`}
                onClick={() => setColor(swatch)}
                sx={{
                  width: 24,
                  height: 24,
                  borderRadius: "50%",
                  bgcolor: swatch,
                  border: 2,
                  borderColor: color === swatch ? "primary.main" : "divider",
                  cursor: "pointer",
                }}
              />
            ))}
          </Box>
          <Box sx={{ display: "flex", alignItems: "center", gap: 0.5, minWidth: 120, ml: 1 }}>
            {SIZES.map((value) => (
              <Box
                key={value}
                component="button"
                type="button"
                aria-label={`size ${value}`}
                onClick={() => setSize(value)}
                sx={{
                  width: 28,
                  height: 28,
                  borderRadius: 1,
                  border: 1,
                  borderColor: size === value ? "primary.main" : "divider",
                  bgcolor: "background.default",
                  display: "grid",
                  placeItems: "center",
                  cursor: "pointer",
                }}
              >
                <Box sx={{ width: Math.min(18, value), height: Math.min(18, value), borderRadius: "50%", bgcolor: "text.primary" }} />
              </Box>
            ))}
          </Box>
          <Box sx={{ flex: 1 }} />
          <Tooltip title="Undo">
            <span>
              <IconButton size="small" onClick={undo} disabled={undoStack.length === 0} data-testid="drawing-undo">
                <UndoIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
          <Tooltip title="Redo">
            <span>
              <IconButton size="small" onClick={redo} disabled={redoStack.length === 0} data-testid="drawing-redo">
                <RedoIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
          <Tooltip title="Clear">
            <span>
              <IconButton size="small" onClick={clear} disabled={doc.strokes.length === 0}>
                <ClearIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        </Box>

        <Box sx={{ border: 1, borderColor: "divider", borderRadius: 1, overflow: "hidden", bgcolor: "#fff" }}>
          <canvas
            ref={canvasRef}
            width={doc.width}
            height={doc.height}
            data-testid="drawing-canvas"
            onPointerDown={startStroke}
            onPointerMove={moveStroke}
            onPointerUp={endStroke}
            onPointerCancel={endStroke}
            style={{ display: "block", width: "100%", height: "auto", touchAction: "none", cursor: "crosshair" }}
          />
        </Box>
        <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 1 }}>
          Draw with the mouse, pen or finger. Strokes are saved for later editing; the PNG is the map preview.
        </Typography>
        {loading && <Typography variant="body2" sx={{ mt: 1 }}>Loading strokes…</Typography>}
        {error && (
          <Alert severity="error" sx={{ mt: 2 }} data-testid="drawing-error">
            {error}
          </Alert>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={busy}>Cancel</Button>
        <Button
          variant="contained"
          onClick={() => void save()}
          disabled={busy || loading || doc.strokes.length === 0}
          data-testid="drawing-save"
        >
          {busy ? "Saving…" : attachment ? "Save changes" : "Add drawing"}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
