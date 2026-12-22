import { useEffect, useRef, useState } from "react";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import IconButton from "@mui/material/IconButton";
import Typography from "@mui/material/Typography";
import CloseIcon from "@mui/icons-material/Close";
import RestartAltIcon from "@mui/icons-material/RestartAlt";
import ZoomInIcon from "@mui/icons-material/ZoomIn";
import ZoomOutIcon from "@mui/icons-material/ZoomOut";
import { api } from "../api/client";
import type { Attachment } from "../api/types";

interface Props {
  attachment: Attachment | null;
  onClose: () => void;
}

// Full-screen preview: images zoom at the cursor and pan by dragging; videos
// get native controls. Escape closes through the dialog.
export function Lightbox({ attachment, onClose }: Props) {
  const [view, setView] = useState({ scale: 1, x: 0, y: 0 });
  const surfaceRef = useRef<HTMLDivElement | null>(null);
  const dragRef = useRef<{ startX: number; startY: number; x: number; y: number } | null>(null);

  useEffect(() => {
    setView({ scale: 1, x: 0, y: 0 });
  }, [attachment?.id]);

  useEffect(() => {
    const el = surfaceRef.current;
    if (!el || !attachment) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const factor = Math.exp(-e.deltaY * 0.0015);
      setView((v) => ({ ...v, scale: Math.min(8, Math.max(0.2, v.scale * factor)) }));
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [attachment]);

  useEffect(() => {
    if (!attachment) return;
    const isImage = attachment.mime.startsWith("image/");
    if (!isImage) return;
    const onKey = (event: KeyboardEvent) => {
      let handled = true;
      if (event.key === "h") setView((v) => ({ ...v, x: v.x - 40 }));
      else if (event.key === "l") setView((v) => ({ ...v, x: v.x + 40 }));
      else if (event.key === "j") setView((v) => ({ ...v, y: v.y + 40 }));
      else if (event.key === "k") setView((v) => ({ ...v, y: v.y - 40 }));
      else if (event.key === "+" || event.key === "=") {
        setView((v) => ({ ...v, scale: Math.min(8, v.scale * 1.25) }));
      } else if (event.key === "-") {
        setView((v) => ({ ...v, scale: Math.max(0.2, v.scale / 1.25) }));
      } else if (event.key === "0") {
        setView({ scale: 1, x: 0, y: 0 });
      } else {
        handled = false;
      }
      if (handled) event.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [attachment]);

  if (!attachment) return null;

  const url = api.attachmentURL(attachment.id);
  const mime = attachment.mime.toLowerCase().split(";")[0].trim();
  const isImage = attachment.mime.startsWith("image/");
  const isVideo = attachment.mime.startsWith("video/");
  const isAudio = attachment.mime.startsWith("audio/");
  const isPdf = mime === "application/pdf";

  const reset = () => setView({ scale: 1, x: 0, y: 0 });

  return (
    <Dialog
      open={!!attachment}
      onClose={onClose}
      fullScreen
      slotProps={{ paper: { sx: { bgcolor: "#05070b" } } }}
    >
      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          gap: 1,
          px: 2,
          py: 1,
          borderBottom: 1,
          borderColor: "divider",
          flexShrink: 0,
        }}
      >
        <Typography sx={{ flex: 1, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
          {attachment.filename}
        </Typography>
        {isImage && (
          <>
            <IconButton
              size="small"
              aria-label="zoom in"
              onClick={() => setView((v) => ({ ...v, scale: Math.min(8, v.scale * 1.25) }))}
            >
              <ZoomInIcon fontSize="small" />
            </IconButton>
            <IconButton
              size="small"
              aria-label="zoom out"
              onClick={() => setView((v) => ({ ...v, scale: Math.max(0.2, v.scale / 1.25) }))}
            >
              <ZoomOutIcon fontSize="small" />
            </IconButton>
            <IconButton size="small" aria-label="reset zoom" onClick={reset}>
              <RestartAltIcon fontSize="small" />
            </IconButton>
          </>
        )}
        <IconButton size="small" onClick={onClose} aria-label="close preview">
          <CloseIcon fontSize="small" />
        </IconButton>
      </Box>
      <Box
        ref={surfaceRef}
        sx={{
          flex: 1,
          minHeight: 0,
          display: isPdf ? "block" : "grid",
          placeItems: "center",
          overflow: "hidden",
          cursor: isImage ? "grab" : "default",
          touchAction: "none",
        }}
        onPointerDown={(e) => {
          if (!isImage) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          dragRef.current = { startX: e.clientX, startY: e.clientY, x: view.x, y: view.y };
        }}
        onPointerMove={(e) => {
          const drag = dragRef.current;
          if (!drag) return;
          setView((v) => ({
            ...v,
            x: drag.x + (e.clientX - drag.startX),
            y: drag.y + (e.clientY - drag.startY),
          }));
        }}
        onPointerUp={() => {
          dragRef.current = null;
        }}
        onDoubleClick={() => {
          if (isImage) reset();
        }}
      >
        {isImage && (
          <img
            src={url}
            alt={attachment.filename}
            draggable={false}
            style={{
              maxWidth: "92vw",
              maxHeight: "82vh",
              transform: `translate(${view.x}px, ${view.y}px) scale(${view.scale})`,
              transition: dragRef.current ? "none" : "transform 80ms ease-out",
              userSelect: "none",
            }}
          />
        )}
        {isVideo && (
          <video src={url} controls autoPlay style={{ maxWidth: "92vw", maxHeight: "82vh" }} />
        )}
        {isAudio && (
          <audio
            data-testid="audio-preview"
            src={url}
            controls
            style={{ width: "min(720px, 90vw)" }}
          />
        )}
        {isPdf && (
          <iframe
            data-testid="pdf-preview"
            title={attachment.filename}
            src={url}
            style={{ width: "100%", height: "100%", border: 0, background: "#fff" }}
          />
        )}
        {!isImage && !isVideo && !isAudio && !isPdf && (
          <Box sx={{ textAlign: "center", p: 3 }}>
            <Typography variant="body1" sx={{ mb: 1 }}>
              {attachment.mime}
            </Typography>
            <Button href={url} target="_blank" rel="noreferrer" variant="outlined">
              Open file
            </Button>
          </Box>
        )}
      </Box>
    </Dialog>
  );
}
