import { useEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties, PointerEvent as ReactPointerEvent } from "react";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import IconButton from "@mui/material/IconButton";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import AddLinkIcon from "@mui/icons-material/AddLink";
import AttachFileIcon from "@mui/icons-material/AttachFile";
import CenterFocusStrongIcon from "@mui/icons-material/CenterFocusStrong";
import DeleteOutlinedIcon from "@mui/icons-material/DeleteOutlined";
import EditIcon from "@mui/icons-material/Edit";
import GestureIcon from "@mui/icons-material/Gesture";
import LinkIcon from "@mui/icons-material/Link";
import LinkOffIcon from "@mui/icons-material/LinkOff";
import OpenInNewIcon from "@mui/icons-material/OpenInNew";
import OpenWithIcon from "@mui/icons-material/OpenWith";
import PushPinIcon from "@mui/icons-material/PushPin";
import RefreshIcon from "@mui/icons-material/Refresh";
import SellIcon from "@mui/icons-material/Sell";
import SubjectIcon from "@mui/icons-material/Subject";
import TuneIcon from "@mui/icons-material/Tune";
import VisibilityIcon from "@mui/icons-material/Visibility";
import { api } from "../api/client";
import type { Attachment, Note } from "../api/types";
import { panBy, zoomAt, type Vec, type Viewport } from "../canvas/viewport";
import { buildDetailObstacles, layoutDetailTree, type DetailRect } from "../details/layout";
import { renderMarkdownText } from "../markdown/markdown";
import type { DetailNode, DetailTree } from "../details/tree";
import type { GraphIndex } from "../model/graph";
import { nodeKey, parseNodeKey } from "../model/graph";
import {
  attachmentsLinkableTo,
  googleMapsURL,
  linkLabel,
  linkableNotesForAttachment,
  osmEmbedURL,
  youtubeEmbedURL,
} from "../model/links";
import { ListPicker, type PickerItem } from "./ListPicker";
import { resolveWikiTarget } from "../wiki/resolve";
import { CopyBodyButton } from "./CopyBodyButton";
import { MarkdownBody } from "./MarkdownBody";
import { TaskRuntime } from "./TaskRuntime";
import { TaskSchedule } from "./TaskSchedule";

// Magenta accent is reserved for virtual detail children so they can never
// be confused with real note/goal/plan/task/intent colors or relation colors.
export const DETAIL_ACCENT = "#ff79c6";
const DETAIL_FILL = "#231a2d";
const DETAIL_FILL_LEAF = "#1e1828";

const NOTE_W = 260;
const NOTE_H = 70;
const FILE_W = 132;
const FILE_H = 132;

export interface NodeActions {
  busy: boolean;
  onAttach: (noteID: string, files: File[]) => void;
  onLink: (attachmentID: string, noteID: string) => void;
  onUnlink: (attachmentID: string, noteID: string) => void;
  onTogglePin: () => void;
  onTask: (noteID: string) => void;
  onGoalNext: (noteID: string) => void;
  onRename: (noteID: string) => void;
  onEditBody: (noteID: string) => void;
  onEditTags: (noteID: string) => void;
  onRemoveTag: (noteID: string, tag: string) => void;
  onMove: (noteID: string) => void;
  onDelete: (noteID: string) => void;
  onRelate: (noteID: string) => void;
  onRemoveRelation: (fromID: string, toID: string, kind: string) => void;
  onPreview: (attachmentID: string) => void;
  onDeleteAttachment: (attachmentID: string) => void;
  onAddLink: (noteID: string) => void;
  onAddDrawing: (noteID: string) => void;
  onEditDrawing: (attachmentID: string) => void;
  onRefreshLink: (attachmentID: string) => void;
  onFocus: (key: string) => void;
  onProperties: (noteID: string) => void;
  onPreviewBody: (noteID: string) => void;
  onWikiLink: (target: string) => void;
  onWikiNote: (noteID: string) => void;
}

interface Props {
  index: GraphIndex;
  tree: DetailTree;
  rootPos: Vec;
  positions: Map<string, Vec>;
  viewport: Viewport;
  onViewportChange: (viewport: Viewport) => void;
  pinned: boolean;
  executionVersion: number;
  actions: NodeActions;
  onCopied?: () => void;
}

interface PanState {
  start: Vec;
  viewport: Viewport;
  moved: boolean;
  pointerId: number;
}

function clipStart(center: Vec, halfW: number, halfH: number, target: Vec): Vec {
  const dx = target.x - center.x;
  const dy = target.y - center.y;
  if (dx === 0 && dy === 0) return center;
  const scale = Math.min(
    halfW > 0 ? halfW / Math.max(Math.abs(dx), 1e-6) : Infinity,
    halfH > 0 ? halfH / Math.max(Math.abs(dy), 1e-6) : Infinity,
  );
  if (!Number.isFinite(scale) || scale >= 1) return center;
  return { x: center.x + dx * scale, y: center.y + dy * scale };
}

// DetailChildren renders the selected element's state/actions as virtual
// children on the map. They are a derived DOM overlay anchored in world
// coordinates: pan/zoom moves them with the map, they are never persisted and
// they do not participate in graph layout or API/MCP.
export function DetailChildren({
  index,
  tree,
  rootPos,
  positions,
  viewport,
  onViewportChange,
  pinned,
  executionVersion,
  actions,
  onCopied,
}: Props) {
  const layerRef = useRef<HTMLDivElement | null>(null);
  const viewportRef = useRef(viewport);
  viewportRef.current = viewport;
  const onViewportRef = useRef(onViewportChange);
  onViewportRef.current = onViewportChange;
  const panRef = useRef<PanState | null>(null);
  const [pickingLinkFor, setPickingLinkFor] = useState<string | null>(null);
  const [pickingNoteFor, setPickingNoteFor] = useState<string | null>(null);
  const [measuredSizes, setMeasuredSizes] = useState<Map<string, { w: number; h: number }>>(
    () => new Map(),
  );
  const measuredRef = useRef(measuredSizes);
  measuredRef.current = measuredSizes;

  const rootRef = parseNodeKey(tree.rootKey);
  const rootNote = rootRef.kind === "note" ? index.notes.get(rootRef.id) : undefined;
  const rootBoxW = rootRef.kind === "note" ? NOTE_W : FILE_W;
  const rootBoxH =
    rootRef.kind === "note" ? (rootNote?.body?.trim() ? 340 : NOTE_H) : FILE_H;
  const obstacles = useMemo(
    () => buildDetailObstacles(index, positions, tree.rootKey),
    [index, positions, tree.rootKey],
  );
  const rects = useMemo(
    () =>
      layoutDetailTree(tree, rootPos, {
        obstacles,
        sizes: measuredSizes,
        rootSize: { w: rootBoxW, h: rootBoxH },
      }),
    [tree, rootPos.x, rootPos.y, obstacles, measuredSizes, rootBoxW, rootBoxH],
  );

  // Every card's height is content-dependent (link previews with images,
  // wrapping titles/descriptions, Body text). Measure the real DOM boxes so
  // layout stacks complete cards without later sections covering buttons.
  useEffect(() => {
    const layer = layerRef.current;
    if (!layer) return;
    const measure = () => {
      const next = new Map(measuredRef.current);
      let changed = false;
      for (const el of layer.querySelectorAll<HTMLElement>("[data-detail-node]")) {
        const id = el.dataset.detailNode;
        if (!id) continue;
        const w = el.offsetWidth;
        const h = el.offsetHeight;
        if (w <= 0 || h <= 0) continue;
        const previous = next.get(id);
        if (
          !previous ||
          Math.abs(previous.w - w) > 0.5 ||
          Math.abs(previous.h - h) > 0.5
        ) {
          next.set(id, { w, h });
          changed = true;
        }
      }
      if (!changed) return;
      measuredRef.current = next;
      setMeasuredSizes(next);
    };
    measure();
    const observer = new ResizeObserver(measure);
    for (const el of layer.querySelectorAll<HTMLElement>("[data-detail-node]")) {
      observer.observe(el);
    }
    return () => observer.disconnect();
  }, [tree]);

  // Wheel over the cards still zooms the map (no inner scrolling); the native
  // listener is required because React wheel handlers are passive.
  useEffect(() => {
    const el = layerRef.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = el.getBoundingClientRect();
      const point = { x: e.clientX - rect.left, y: e.clientY - rect.top };
      const factor = Math.exp(-e.deltaY * 0.0015);
      onViewportRef.current(
        zoomAt(viewportRef.current, point, viewportRef.current.zoom * factor),
      );
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, []);

  const isInteractive = (target: EventTarget | null): boolean =>
    target instanceof Element &&
    !!target.closest('button, a, input, textarea, select, label, iframe, [role="button"]');

  const onCardPointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 || isInteractive(e.target)) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    panRef.current = {
      start: { x: e.clientX, y: e.clientY },
      viewport: viewportRef.current,
      moved: false,
      pointerId: e.pointerId,
    };
  };
  const onCardPointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    const pan = panRef.current;
    if (!pan || pan.pointerId !== e.pointerId) return;
    const dx = e.clientX - pan.start.x;
    const dy = e.clientY - pan.start.y;
    if (!pan.moved && Math.hypot(dx, dy) > 3) pan.moved = true;
    if (pan.moved) onViewportRef.current(panBy(pan.viewport, dx, dy));
  };
  const onCardPointerUp = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (panRef.current?.pointerId === e.pointerId) panRef.current = null;
  };

  const toScreen = (pos: Vec): Vec => ({
    x: viewport.x + pos.x * viewport.zoom,
    y: viewport.y + pos.y * viewport.zoom,
  });
  const rectScreen = (r: DetailRect): Vec => toScreen({ x: r.x, y: r.y });
  const rootScreen = toScreen(rootPos);
  const rootW = rootBoxW * viewport.zoom;
  const rootH = rootBoxH * viewport.zoom;

  const sectionCount = (node: DetailNode): number => {
    const children = tree.items.filter((n) => n.parent === node.id);
    if (node.section === "attachments") {
      return children.filter((n) => n.kind === "attachment").length;
    }
    if (node.section === "relations") {
      return children.filter((n) => n.kind === "relation").length;
    }
    return children.length;
  };

  const cardSx = (rect: DetailRect, leaf: boolean): CSSProperties => {
    const pos = rectScreen(rect);
    return {
      position: "absolute",
      left: pos.x,
      top: pos.y,
      width: rect.w,
      transform: `translate(-50%, -50%) scale(${viewport.zoom})`,
      transformOrigin: "center center",
      pointerEvents: "auto",
      backgroundColor: leaf ? DETAIL_FILL_LEAF : DETAIL_FILL,
      border: `1.5px dashed ${DETAIL_ACCENT}`,
      borderRadius: 8,
      padding: leaf ? 6 : 8,
      color: "#d5deeb",
      boxShadow: "0 8px 22px rgba(0, 0, 0, 0.38)",
      cursor: "grab",
      touchAction: "none",
      boxSizing: "border-box",
    };
  };

  return (
    <div
      ref={layerRef}
      data-testid="detail-children"
      data-detail-accent={DETAIL_ACCENT}
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 5,
        pointerEvents: "none",
        overflow: "hidden",
      }}
    >
      <svg
        aria-hidden="true"
        style={{ position: "absolute", inset: 0, width: "100%", height: "100%", pointerEvents: "none" }}
      >
        <g
          stroke={DETAIL_ACCENT}
          strokeWidth={1.5}
          strokeDasharray="6 5"
          opacity={0.7}
          fill="none"
        >
          {tree.sections.map((section) => {
            const rect = rects.get(section.id);
            if (!rect) return null;
            const target = rectScreen(rect);
            const start = clipStart(rootScreen, rootW / 2, rootH / 2, target);
            return (
              <line
                key={`edge-root-${section.id}`}
                data-detail-edge="root"
                x1={start.x}
                y1={start.y}
                x2={target.x}
                y2={target.y}
              />
            );
          })}
          {tree.items.map((item) => {
            const rect = rects.get(item.id);
            const parentRect = rects.get(item.parent);
            if (!rect || !parentRect) return null;
            const a = rectScreen(parentRect);
            const b = rectScreen(rect);
            return (
              <line
                key={`edge-item-${item.id}`}
                data-detail-edge="item"
                x1={a.x}
                y1={a.y}
                x2={b.x}
                y2={b.y}
              />
            );
          })}
        </g>
      </svg>

      {tree.sections.map((node) => {
        const rect = rects.get(node.id);
        if (!rect) return null;
        const count = sectionCount(node);
        const showCount = ["relations", "attachments", "usage"].includes(node.section);
        const empty =
          node.section === "relations" && count === 0
            ? "none"
            : node.section === "usage" && count === 0
              ? "no users"
              : null;
        return (
          <div
            key={node.id}
            data-testid={node.section === "relations" ? "panel-relations" : undefined}
            data-detail-node={node.id}
            data-detail-kind="section"
            data-detail-section={node.section}
            style={cardSx(rect, false)}
            onPointerDown={onCardPointerDown}
            onPointerMove={onCardPointerMove}
            onPointerUp={onCardPointerUp}
            onPointerCancel={onCardPointerUp}
          >
            <Typography
              variant="caption"
              sx={{
                display: "block",
                color: DETAIL_ACCENT,
                fontWeight: 700,
                letterSpacing: 0.4,
                lineHeight: 1.2,
                whiteSpace: "nowrap",
                overflow: "hidden",
                textOverflow: "ellipsis",
              }}
            >
              STATE · {node.title}
              {showCount ? ` (${count})` : ""}
            </Typography>
            {empty && (
              <Typography variant="caption" color="text.disabled" sx={{ display: "block" }}>
                {empty}
              </Typography>
            )}
          </div>
        );
      })}

      {tree.items.map((node) => {
        const rect = rects.get(node.id);
        if (!rect) return null;
        const pos = rectScreen(rect);
        return (
          <div
            key={node.id}
            data-testid={node.kind === "attachment" ? `detail-attachment-${node.attachmentID ?? ""}` : undefined}
            data-detail-node={node.id}
            data-detail-kind={node.kind}
            data-detail-section={node.section}
            data-detail-action={node.action}
            style={{ ...cardSx(rect, true), left: pos.x, top: pos.y }}
            onPointerDown={onCardPointerDown}
            onPointerMove={onCardPointerMove}
            onPointerUp={onCardPointerUp}
            onPointerCancel={onCardPointerUp}
          >
            <DetailItem
              node={node}
              index={index}
              pinned={pinned}
              executionVersion={executionVersion}
              actions={actions}
              onCopied={onCopied}
              onPickLinkForNote={setPickingLinkFor}
              onPickNoteForAttachment={setPickingNoteFor}
            />
          </div>
        );
      })}

      <PickerDialog
        open={pickingLinkFor !== null}
        title="Link an existing file"
        empty="Every stored file is already on this note."
        onClose={() => setPickingLinkFor(null)}
        onPick={(attachmentID) => {
          const noteID = pickingLinkFor;
          setPickingLinkFor(null);
          if (noteID) actions.onLink(attachmentID, noteID);
        }}
        items={(pickingLinkFor ? attachmentsLinkableTo(index, pickingLinkFor) : []).map((a) => ({
          key: a.id,
          primary: a.filename,
          secondary: ownerLabel(index, a),
        }))}
      />
      <PickerDialog
        open={pickingNoteFor !== null}
        title="Link this file to a note"
        empty="Every note already uses this file."
        onClose={() => setPickingNoteFor(null)}
        onPick={(noteID) => {
          const attachmentID = pickingNoteFor;
          setPickingNoteFor(null);
          if (attachmentID) actions.onLink(attachmentID, noteID);
        }}
        items={(pickingNoteFor ? linkableNotesForAttachment(index, pickingNoteFor) : []).map((n) => ({
          key: n.id,
          primary: n.title,
          secondary: n.type,
        }))}
      />
    </div>
  );
}

function DetailItem({
  node,
  index,
  pinned,
  executionVersion,
  actions,
  onCopied,
  onPickLinkForNote,
  onPickNoteForAttachment,
}: {
  node: DetailNode;
  index: GraphIndex;
  pinned: boolean;
  executionVersion: number;
  actions: NodeActions;
  onCopied?: () => void;
  onPickLinkForNote: (noteID: string | null) => void;
  onPickNoteForAttachment: (attachmentID: string | null) => void;
}) {
  const note = node.noteID ? index.notes.get(node.noteID) : undefined;
  const attachment = node.attachmentID ? index.attachments.get(node.attachmentID) : undefined;

  switch (node.kind) {
    case "property": {
      if (node.testId === "panel-title") {
        return (
          <Typography
            variant="body2"
            data-testid="panel-title"
            sx={{ fontWeight: 600, wordBreak: "break-word", userSelect: "text" }}
          >
            {node.value}
          </Typography>
        );
      }
      const label = `${node.title}: ${node.value ?? ""}`;
      const clickable = node.action === "properties" && !!node.noteID;
      return (
        <Chip
          size="small"
          data-testid={node.testId}
          label={label}
          color={node.title === "type" ? "primary" : "default"}
          variant="outlined"
          onClick={clickable ? () => actions.onProperties(node.noteID!) : undefined}
          sx={{ maxWidth: "100%", cursor: clickable ? "pointer" : "default" }}
        />
      );
    }
    case "tag":
      return (
        <Chip
          size="small"
          data-testid="detail-tag"
          label={node.title}
          onDelete={
            actions.busy || !node.noteID || !node.tag
              ? undefined
              : () => actions.onRemoveTag(node.noteID!, node.tag!)
          }
        />
      );
    case "meta":
      return (
        <Box sx={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", gap: 1 }}>
          <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: "nowrap" }}>
            {node.title}
          </Typography>
          <Typography variant="body2" sx={{ textAlign: "right", wordBreak: "break-word" }}>
            {node.value}
          </Typography>
        </Box>
      );
    case "runtime":
      return note ? <TaskRuntime note={note} refreshKey={executionVersion} /> : null;
    case "schedule":
      return note ? <TaskSchedule note={note} /> : null;
    case "body": {
      const bodyText = note?.body ?? node.value ?? "";
      return (
        <Box sx={{ display: "flex", flexDirection: "column", gap: 0.75 }}>
          <Box sx={{ display: "flex", justifyContent: "flex-end" }}>
            <CopyBodyButton
              text={renderMarkdownText(bodyText)}
              testId="copy-body-detail"
              onCopied={onCopied}
            />
          </Box>
          <Box
            sx={{
              bgcolor: "background.default",
              borderRadius: 1,
              p: 1,
              fontSize: 13,
              wordBreak: "break-word",
            }}
          >
            <MarkdownBody
              body={bodyText}
              resolveWiki={(target) => resolveWikiTarget(target, index.notes.values()).status}
              onWikiLink={actions.onWikiLink}
            />
          </Box>
        </Box>
      );
    }
    case "wiki": {
      const direction = node.wikiDirection === "in" ? "in" : "out";
      const status = node.wikiStatus ?? "resolved";
      const caption =
        direction === "in"
          ? "← mentions this note"
          : status === "resolved"
            ? "→ linked note"
            : status === "ambiguous"
              ? "→ multiple matching notes"
              : "→ missing note";
      const canOpen = status !== "missing" && !actions.busy;
      return (
        <Box sx={{ display: "flex", alignItems: "center", gap: 0.5 }}>
          <Box sx={{ flex: 1, minWidth: 0 }}>
            <Typography variant="body2" noWrap title={node.title}>
              {node.title}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {caption}
              {node.value ? ` · ${node.value}` : ""}
            </Typography>
          </Box>
          <Tooltip title={direction === "in" ? "Open mention" : "Open linked note"}>
            <span>
              <IconButton
                size="small"
                aria-label="open wiki link"
                disabled={!canOpen}
                onClick={() => {
                  if (!canOpen) return;
                  if (node.wikiNoteID) actions.onWikiNote(node.wikiNoteID);
                  else if (node.wikiTarget) actions.onWikiLink(node.wikiTarget);
                }}
                data-testid="detail-wiki-link"
                data-wiki-direction={direction}
                data-wiki-status={status}
              >
                <CenterFocusStrongIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        </Box>
      );
    }
    case "relation": {
      const rel = node.relation;
      if (!rel) return null;
      const secondary =
        rel.kind === "related_to"
          ? "related_to"
          : rel.direction === "in"
            ? `← ${rel.kind} (incoming)`
            : `${rel.kind} → (outgoing)`;
      return (
        <Box sx={{ display: "flex", alignItems: "center", gap: 0.5 }}>
          <Box sx={{ flex: 1, minWidth: 0 }}>
            <Typography variant="body2" noWrap title={rel.title}>
              {rel.title}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {secondary}
            </Typography>
          </Box>
          <Tooltip title="Focus on map">
            <IconButton
              size="small"
              aria-label="focus relation"
              onClick={() => actions.onFocus(nodeKey({ kind: "note", id: rel.otherID }))}
            >
              <CenterFocusStrongIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          <Tooltip title="Remove relation">
            <span>
              <IconButton
                size="small"
                aria-label="remove relation"
                disabled={actions.busy}
                onClick={() => actions.onRemoveRelation(rel.from, rel.to, rel.kind)}
              >
                <LinkOffIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        </Box>
      );
    }
    case "attachment": {
      if (!attachment || !node.noteID) return null;
      const kind = attachmentKind(attachment);
      const a = attachment;
      return (
        <Box sx={{ display: "flex", alignItems: "center", gap: 0.5 }}>
          <AttachmentIcon attachment={a} />
          <Box sx={{ flex: 1, minWidth: 0 }}>
            <Typography variant="body2" noWrap title={attachmentKind(a) === "link" ? linkLabel(a) : a.filename}>
              {attachmentKind(a) === "link" ? linkLabel(a) : a.filename}
            </Typography>
            <Typography variant="caption" color="text.secondary" noWrap>
              {attachmentKind(a) === "link"
                ? `${a.provider ?? "link"}${a.site_name ? ` · ${a.site_name}` : ""}`
                : `${formatBytes(a.size)}${a.width ? ` · ${a.width}×${a.height}` : ""}${
                    a.note_id !== node.noteID ? " · linked" : ""
                  }`}
            </Typography>
          </Box>
          {kind === "link" ? (
            <>
              <Tooltip title="Open in browser">
                <IconButton
                  size="small"
                  aria-label="open link"
                  onClick={() => window.open(a.url, "_blank", "noopener,noreferrer")}
                >
                  <OpenInNewIcon fontSize="small" />
                </IconButton>
              </Tooltip>
              <Tooltip title="Refresh preview">
                <span>
                  <IconButton
                    size="small"
                    aria-label="refresh link"
                    disabled={actions.busy}
                    onClick={() => actions.onRefreshLink(a.id)}
                  >
                    <RefreshIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>
            </>
          ) : kind === "drawing" ? (
            <Tooltip title="Edit drawing">
              <span>
                <IconButton
                  size="small"
                  aria-label="edit drawing"
                  disabled={actions.busy}
                  onClick={() => actions.onEditDrawing(a.id)}
                >
                  <EditIcon fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
          ) : (
            <Tooltip title="Preview">
              <IconButton size="small" aria-label="preview" onClick={() => actions.onPreview(a.id)}>
                <VisibilityIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
          <Tooltip title="Focus on map">
            <IconButton
              size="small"
              aria-label="focus"
              onClick={() => actions.onFocus(nodeKey({ kind: "attachment", id: a.id }))}
            >
              <CenterFocusStrongIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {a.note_id !== node.noteID ? (
            <Tooltip title="Unlink from this note">
              <span>
                <IconButton
                  size="small"
                  aria-label="unlink"
                  disabled={actions.busy}
                  onClick={() => actions.onUnlink(a.id, node.noteID!)}
                >
                  <LinkOffIcon fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
          ) : (
            <Tooltip title="Delete this attachment">
              <span>
                <IconButton
                  size="small"
                  aria-label="delete attachment"
                  disabled={actions.busy}
                  onClick={() => actions.onDeleteAttachment(a.id)}
                  data-testid="delete-attachment-row"
                >
                  <DeleteOutlinedIcon fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
          )}
        </Box>
      );
    }
    case "usage":
      return (
        <Box>
          <Typography variant="body2" noWrap title={node.title}>
            {node.title}
          </Typography>
          <Typography variant="caption" color="text.secondary">
            {node.usageKind === "owner"
              ? "owner · privacy origin"
              : `${note?.type ?? "note"} · linked`}
          </Typography>
        </Box>
      );
    case "preview": {
      if (!attachment) return null;
      return <AttachmentPreview attachment={attachment} actions={actions} />;
    }
    case "action":
      return (
        <ActionItem
          node={node}
          index={index}
          note={note}
          attachment={attachment}
          pinned={pinned}
          actions={actions}
          onPickLinkForNote={onPickLinkForNote}
          onPickNoteForAttachment={onPickNoteForAttachment}
        />
      );
    default:
      return null;
  }
}

function ActionItem({
  node,
  index,
  note,
  attachment,
  pinned,
  actions,
  onPickLinkForNote,
  onPickNoteForAttachment,
}: {
  node: DetailNode;
  index: GraphIndex;
  note?: Note;
  attachment?: Attachment;
  pinned: boolean;
  actions: NodeActions;
  onPickLinkForNote: (noteID: string | null) => void;
  onPickNoteForAttachment: (attachmentID: string | null) => void;
}) {
  const buttonSx = { width: "100%", justifyContent: "flex-start", textTransform: "none" as const };
  switch (node.action) {
    case "pin":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<PushPinIcon />}
          disabled={actions.busy}
          onClick={actions.onTogglePin}
          sx={buttonSx}
        >
          {pinned ? "Unpin" : "Pin"}
        </Button>
      );
    case "task":
      return (
        <Button
          size="small"
          fullWidth
          disabled={actions.busy}
          onClick={() => note && actions.onTask(note.id)}
          data-testid="task-edit"
          sx={buttonSx}
        >
          Task attrs
        </Button>
      );
    case "goal-next":
      return (
        <Button
          size="small"
          fullWidth
          disabled={actions.busy}
          onClick={() => note && actions.onGoalNext(note.id)}
          data-testid="goal-next"
          sx={buttonSx}
        >
          Next action
        </Button>
      );
    case "rename":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<EditIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onRename(note.id)}
          sx={buttonSx}
        >
          Rename
        </Button>
      );
    case "body":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<SubjectIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onEditBody(note.id)}
          sx={buttonSx}
        >
          Body
        </Button>
      );
    case "preview-body":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<VisibilityIcon />}
          disabled={actions.busy || !note?.body?.trim()}
          onClick={() => note && actions.onPreviewBody(note.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Preview
        </Button>
      );
    case "tags":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<SellIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onEditTags(note.id)}
          sx={buttonSx}
        >
          Tags
        </Button>
      );
    case "move":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<OpenWithIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onMove(note.id)}
          sx={buttonSx}
        >
          Move
        </Button>
      );
    case "relate":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<LinkIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onRelate(note.id)}
          sx={buttonSx}
        >
          Relate
        </Button>
      );
    case "properties":
      return (
        <Button
          size="small"
          fullWidth
          startIcon={<TuneIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onProperties(note.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Properties
        </Button>
      );
    case "delete":
      return (
        <Button
          size="small"
          fullWidth
          color="error"
          startIcon={<DeleteOutlinedIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onDelete(note.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Delete
        </Button>
      );
    case "attach-file":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<AttachFileIcon />}
          component="label"
          disabled={actions.busy}
          sx={buttonSx}
        >
          Attach file
          <input
            hidden
            multiple
            type="file"
            onChange={(e) => {
              const files = [...(e.target.files ?? [])];
              e.target.value = "";
              if (files.length > 0 && note) actions.onAttach(note.id, files);
            }}
          />
        </Button>
      );
    case "link-existing":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<LinkIcon />}
          disabled={actions.busy || !note || attachmentsLinkableTo(index, note.id).length === 0}
          onClick={() => note && onPickLinkForNote(note.id)}
          sx={buttonSx}
        >
          Link existing
        </Button>
      );
    case "add-link":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<AddLinkIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onAddLink(note.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Add link
        </Button>
      );
    case "add-drawing":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<GestureIcon />}
          disabled={actions.busy}
          onClick={() => note && actions.onAddDrawing(note.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Draw
        </Button>
      );
    case "preview-attachment":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<VisibilityIcon />}
          disabled={actions.busy || !attachment}
          onClick={() => attachment && actions.onPreview(attachment.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Preview
        </Button>
      );
    case "edit-drawing":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<EditIcon />}
          disabled={actions.busy}
          onClick={() => attachment && actions.onEditDrawing(attachment.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Edit drawing
        </Button>
      );
    case "pin-position":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<PushPinIcon />}
          disabled={actions.busy}
          onClick={actions.onTogglePin}
          sx={buttonSx}
        >
          {pinned ? "Unpin position" : "Pin position"}
        </Button>
      );
    case "link-to-note":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          startIcon={<LinkIcon />}
          disabled={actions.busy || !attachment || linkableNotesForAttachment(index, attachment.id).length === 0}
          onClick={() => attachment && onPickNoteForAttachment(attachment.id)}
          sx={buttonSx}
        >
          Link to note
        </Button>
      );
    case "delete-attachment":
      return (
        <Button
          size="small"
          fullWidth
          variant="outlined"
          color="error"
          startIcon={<DeleteOutlinedIcon />}
          disabled={actions.busy}
          onClick={() => attachment && actions.onDeleteAttachment(attachment.id)}
          data-testid={node.testId}
          sx={buttonSx}
        >
          Delete attachment
        </Button>
      );
    default:
      return null;
  }
}


function AttachmentPreview({
  attachment,
  actions,
}: {
  attachment: Attachment;
  actions: NodeActions;
}) {
  const kind = attachmentKind(attachment);
  if (kind === "link") {
    return (
      <Box sx={{ display: "flex", flexDirection: "column", gap: 0.75 }}>
        <Typography
          variant="caption"
          data-testid="panel-title"
          sx={{ wordBreak: "break-all", userSelect: "text" }}
        >
          {attachment.filename}
        </Typography>
        <LinkDetails attachment={attachment} actions={actions} />
      </Box>
    );
  }
  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1 }}>
      {attachment.mime.startsWith("image/") && (
        <Box
          component="img"
          src={api.attachmentURL(attachment.id)}
          alt={attachment.filename}
          sx={{ width: "100%", borderRadius: 1, bgcolor: "background.default", display: "block" }}
        />
      )}
      <Typography
        variant="subtitle2"
        data-testid="panel-title"
        title={attachment.filename}
        sx={{ wordBreak: "break-all", userSelect: "text" }}
      >
        {attachment.filename}
      </Typography>
    </Box>
  );
}

function LinkDetails({ attachment, actions }: { attachment: Attachment; actions: NodeActions }) {
  const [embed, setEmbed] = useState<"none" | "video" | "map">("none");
  const video = attachment.provider === "youtube" ? youtubeEmbedURL(attachment.url ?? "") : null;
  const openExternal = () => window.open(attachment.url, "_blank", "noopener,noreferrer");
  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1 }}>
      {attachment.preview_key && (
        <Box
          component="img"
          src={api.previewURL(attachment.id)}
          alt={linkLabel(attachment)}
          sx={{
            width: "100%",
            borderRadius: 1,
            bgcolor: "background.default",
            maxHeight: 180,
            objectFit: "cover",
          }}
        />
      )}
      <Typography variant="subtitle2" data-testid="link-card-title">
        {linkLabel(attachment)}
      </Typography>
      {attachment.description && (
        <Typography variant="body2" color="text.secondary">
          {attachment.description}
        </Typography>
      )}
      <Typography variant="caption" color="text.secondary" sx={{ wordBreak: "break-all" }}>
        {attachment.url}
      </Typography>
      <Box sx={{ display: "flex", flexWrap: "wrap", gap: 0.75 }}>
        {video && (
          <Button
            size="small"
            variant="outlined"
            onClick={() => setEmbed(embed === "video" ? "none" : "video")}
            data-testid="link-play"
          >
            {embed === "video" ? "Hide video" : "Play"}
          </Button>
        )}
        {attachment.provider === "maps" && attachment.geo && (
          <Button
            size="small"
            variant="outlined"
            onClick={() => setEmbed(embed === "map" ? "none" : "map")}
            data-testid="link-map"
          >
            {embed === "map" ? "Hide map" : "Show map"}
          </Button>
        )}
        <Button size="small" startIcon={<OpenInNewIcon />} onClick={openExternal}>
          Open
        </Button>
        <Button
          size="small"
          startIcon={<RefreshIcon />}
          disabled={actions.busy}
          onClick={() => actions.onRefreshLink(attachment.id)}
        >
          Refresh
        </Button>
        {attachment.provider === "maps" && attachment.geo && (
          <Button
            size="small"
            onClick={() =>
              window.open(googleMapsURL(attachment.geo!), "_blank", "noopener,noreferrer")
            }
          >
            Google Maps
          </Button>
        )}
      </Box>
      {embed === "video" && video && (
        <Box
          component="iframe"
          title={linkLabel(attachment)}
          src={video}
          allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
          allowFullScreen
          // YouTube rejects embeds without a Referer (Error 153). This policy
          // sends only the app origin, never the path/query.
          referrerPolicy="strict-origin-when-cross-origin"
          sx={{ width: "100%", aspectRatio: "16 / 9", border: 0, borderRadius: 1 }}
        />
      )}
      {embed === "map" && attachment.geo && (
        <Box
          component="iframe"
          title="OpenStreetMap location"
          src={osmEmbedURL(attachment.geo)}
          referrerPolicy="no-referrer"
          sx={{ width: "100%", aspectRatio: "4 / 3", border: 0, borderRadius: 1 }}
        />
      )}
    </Box>
  );
}

function PickerDialog({
  open,
  title,
  empty,
  items,
  onPick,
  onClose,
}: {
  open: boolean;
  title: string;
  empty: string;
  items: PickerItem[];
  onPick: (key: string) => void;
  onClose: () => void;
}) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>{title}</DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <ListPicker
          bare
          open={open}
          items={items}
          emptyText={empty}
          placeholder="filter…"
          onPick={onPick}
          onClose={onClose}
        />
      </DialogContent>
    </Dialog>
  );
}

function AttachmentIcon({ attachment }: { attachment: Attachment }) {
  const kind = attachmentKind(attachment);
  if (kind === "link" && attachment.preview_key) {
    return (
      <Box
        component="img"
        src={api.previewURL(attachment.id)}
        alt=""
        sx={{ width: 40, height: 40, objectFit: "cover", borderRadius: 1 }}
      />
    );
  }
  if (kind !== "link" && attachment.mime.startsWith("image/")) {
    return (
      <Box
        component="img"
        src={api.attachmentURL(attachment.id)}
        alt={attachment.filename}
        sx={{ width: 40, height: 40, objectFit: "cover", borderRadius: 1 }}
      />
    );
  }
  return (
    <Box
      sx={{
        width: 40,
        height: 40,
        borderRadius: 1,
        bgcolor: "background.default",
        display: "grid",
        placeItems: "center",
        fontSize: 10,
        color: "text.secondary",
        textTransform: "uppercase",
        flexShrink: 0,
      }}
    >
      {kind === "link"
        ? (attachment.provider ?? "LINK").slice(0, 4)
        : kind === "drawing"
          ? "DRAW"
          : (attachment.mime.split("/")[1]?.slice(0, 4) ?? "FILE")}
    </Box>
  );
}

function attachmentKind(attachment: Attachment): "file" | "link" | "drawing" {
  return attachment.kind ?? "file";
}

function ownerLabel(index: GraphIndex, attachment: Attachment): string {
  const owner = index.notes.get(attachment.note_id);
  return `owned by ${owner?.title ?? attachment.note_id}`;
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
