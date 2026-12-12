import { useState } from "react";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import Divider from "@mui/material/Divider";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import AddLinkIcon from "@mui/icons-material/AddLink";
import AttachFileIcon from "@mui/icons-material/AttachFile";
import CloseIcon from "@mui/icons-material/Close";
import GestureIcon from "@mui/icons-material/Gesture";
import OpenInNewIcon from "@mui/icons-material/OpenInNew";
import RefreshIcon from "@mui/icons-material/Refresh";
import DeleteOutlinedIcon from "@mui/icons-material/DeleteOutlined";
import EditIcon from "@mui/icons-material/Edit";
import LinkIcon from "@mui/icons-material/Link";
import LinkOffIcon from "@mui/icons-material/LinkOff";
import OpenWithIcon from "@mui/icons-material/OpenWith";
import PushPinIcon from "@mui/icons-material/PushPin";
import SubjectIcon from "@mui/icons-material/Subject";
import TuneIcon from "@mui/icons-material/Tune";
import SellIcon from "@mui/icons-material/Sell";
import VisibilityIcon from "@mui/icons-material/Visibility";
import CenterFocusStrongIcon from "@mui/icons-material/CenterFocusStrong";
import { api } from "../api/client";
import type { Attachment, Note } from "../api/types";
import type { GraphIndex } from "../model/graph";
import { attachmentRef, nodeKey, parseNodeKey } from "../model/graph";
import {
  attachmentsLinkableTo,
  googleMapsURL,
  linkLabel,
  linkableNotesForAttachment,
  notesUsingAttachment,
  osmEmbedURL,
  youtubeEmbedURL,
} from "../model/links";
import { ListPicker, type PickerItem } from "./ListPicker";
import { MarkdownBody } from "./MarkdownBody";
import { TaskRuntime } from "./TaskRuntime";
import { TaskSchedule } from "./TaskSchedule";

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
}

interface Props {
  index: GraphIndex;
  selected: string | null;
  pinned: boolean;
  executionVersion: number;
  onClose: () => void;
  actions: NodeActions;
}

// Detail panel for the selected node. Read paths show the snapshot; the
// actions here are the write paths: attach files (picker or dropped/pasted
// elsewhere), reuse an existing file node, and unlink a reuse edge.
//
// The panel is persistent and non-modal on purpose: Vim navigation keeps
// working while it is open, and only the picker dialogs take ownership of the
// keyboard.
export function NodeDrawer({ index, selected, pinned, executionVersion, onClose, actions }: Props) {
  const ref = selected ? parseNodeKey(selected) : null;
  const note = ref?.kind === "note" ? index.notes.get(ref.id) : undefined;
  const attachment = ref?.kind === "attachment" ? index.attachments.get(ref.id) : undefined;

  if (!ref) return null;

  return (
    <Box
      component="aside"
      data-testid="node-panel"
      sx={{
        position: "absolute",
        top: 0,
        right: 0,
        bottom: 0,
        width: 390,
        maxWidth: "90vw",
        borderLeft: 1,
        borderColor: "divider",
        bgcolor: "background.paper",
        overflowY: "auto",
        p: 2,
        zIndex: 6,
        boxShadow: "-10px 0 30px rgba(0, 0, 0, 0.35)",
      }}
    >
      <Box sx={{ display: "flex", alignItems: "flex-start", gap: 1, mb: 1 }}>
        <Typography
          variant="subtitle1"
          data-testid="panel-title"
          sx={{ fontWeight: 700, flex: 1, wordBreak: "break-word", lineHeight: 1.3 }}
        >
          {note?.title ?? attachment?.filename ?? "Node"}
        </Typography>
        <IconButton size="small" onClick={onClose} aria-label="close">
          <CloseIcon fontSize="small" />
        </IconButton>
      </Box>
      {note && <NoteDetails note={note} index={index} pinned={pinned} executionVersion={executionVersion} actions={actions} />}
      {attachment && <AttachmentDetails attachment={attachment} index={index} pinned={pinned} actions={actions} />}
    </Box>
  );
}

function NoteDetails({ note, index, pinned, executionVersion, actions }: { note: Note; index: GraphIndex; pinned: boolean; executionVersion: number; actions: NodeActions }) {
  const [picking, setPicking] = useState(false);
  const attachments = index.attachmentsByNote.get(note.id) ?? [];
  const candidates = attachmentsLinkableTo(index, note.id);
  const relations = relationsForNote(index, note.id);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
      <Box sx={{ display: "flex", gap: 0.5, flexWrap: "wrap" }}>
        <Chip
          size="small"
          data-testid="panel-type"
          label={`type: ${note.type}`}
          color="primary"
          variant="outlined"
          onClick={() => actions.onProperties(note.id)}
          sx={{ cursor: "pointer" }}
        />
        <Chip
          size="small"
          data-testid="panel-privacy"
          label={`privacy: ${note.privacy}`}
          variant="outlined"
          onClick={() => actions.onProperties(note.id)}
          sx={{ cursor: "pointer" }}
        />
      </Box>

      <Box data-testid="panel-tags" sx={{ display: "flex", alignItems: "center", gap: 0.5, flexWrap: "wrap" }}>
        <Typography variant="caption" color="text.secondary" sx={{ mr: 0.5 }}>
          TAGS
        </Typography>
        {(note.tags ?? []).length === 0 && (
          <Typography variant="caption" color="text.disabled">
            none
          </Typography>
        )}
        {(note.tags ?? []).map((tag) => (
          <Chip
            key={tag}
            size="small"
            label={`#${tag}`}
            onDelete={actions.busy ? undefined : () => actions.onRemoveTag(note.id, tag)}
          />
        ))}
        <IconButton size="small" onClick={() => actions.onEditTags(note.id)} disabled={actions.busy}>
          <SellIcon fontSize="small" />
        </IconButton>
      </Box>

      {note.task && (
        <Box sx={{ display: "grid", gridTemplateColumns: "repeat(2, 1fr)", gap: 0.5 }}>
          <Meta label="status" value={note.task.status} />
          <Meta label="importance" value={String(note.task.importance)} />
          <Meta label="effort" value={`${note.task.effort_min} min`} />
          <Meta
            label="due"
            value={note.task.due_at ? new Date(note.task.due_at).toLocaleString() : "—"}
          />
        </Box>
      )}

      {note.task && <TaskRuntime note={note} refreshKey={executionVersion} />}
      {note.task && <TaskSchedule note={note} />}

      {note.body && (
        <Box
          sx={{
            p: 1.5,
            bgcolor: "background.default",
            borderRadius: 1,
            maxHeight: 220,
            overflow: "auto",
            fontSize: 13,
          }}
        >
          <MarkdownBody body={note.body} />
        </Box>
      )}

      <Box sx={{ display: "flex", gap: 0.5, flexWrap: "wrap" }}>
        <Button
          size="small"
          startIcon={<PushPinIcon />}
          disabled={actions.busy}
          onClick={actions.onTogglePin}
        >
          {pinned ? "Unpin" : "Pin"}
        </Button>
        {note.task && (
          <Button
            size="small"
            disabled={actions.busy}
            onClick={() => actions.onTask(note.id)}
            data-testid="task-edit"
          >
            Task attrs
          </Button>
        )}
        {note.type === "goal" && (
          <Button
            size="small"
            disabled={actions.busy}
            onClick={() => actions.onGoalNext(note.id)}
            data-testid="goal-next"
          >
            Next action
          </Button>
        )}
        <Button
          size="small"
          startIcon={<EditIcon />}
          disabled={actions.busy}
          onClick={() => actions.onRename(note.id)}
        >
          Rename
        </Button>
        <Button
          size="small"
          startIcon={<SubjectIcon />}
          disabled={actions.busy}
          onClick={() => actions.onEditBody(note.id)}
        >
          Body
        </Button>
        <Button
          size="small"
          startIcon={<VisibilityIcon />}
          disabled={actions.busy || !note.body?.trim()}
          onClick={() => actions.onPreviewBody(note.id)}
        >
          Preview
        </Button>
        <Button
          size="small"
          startIcon={<SellIcon />}
          disabled={actions.busy}
          onClick={() => actions.onEditTags(note.id)}
        >
          Tags
        </Button>
        <Button
          size="small"
          startIcon={<OpenWithIcon />}
          disabled={actions.busy}
          onClick={() => actions.onMove(note.id)}
        >
          Move
        </Button>
        <Button
          size="small"
          startIcon={<LinkIcon />}
          disabled={actions.busy}
          onClick={() => actions.onRelate(note.id)}
        >
          Relate
        </Button>
        <Button
          size="small"
          startIcon={<TuneIcon />}
          disabled={actions.busy}
          onClick={() => actions.onProperties(note.id)}
        >
          Properties
        </Button>
        <Button
          size="small"
          color="error"
          startIcon={<DeleteOutlinedIcon />}
          disabled={actions.busy}
          onClick={() => actions.onDelete(note.id)}
        >
          Delete
        </Button>
      </Box>

      <Divider />

      <Box data-testid="panel-relations" sx={{ display: "flex", alignItems: "center", gap: 1 }}>
        <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>
          RELATIONS ({relations.length})
        </Typography>
        <Button
          size="small"
          startIcon={<LinkIcon />}
          disabled={actions.busy}
          onClick={() => actions.onRelate(note.id)}
        >
          Relate
        </Button>
      </Box>
      {relations.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          none
        </Typography>
      ) : (
        <List dense disablePadding>
          {relations.map((r) => (
            <ListItem key={`${r.from}|${r.kind}|${r.to}`} disableGutters sx={{ gap: 1 }}>
              <ListItemText
                primary={r.title}
                secondary={
                  r.kind === "related_to"
                    ? "related_to"
                    : r.direction === "in"
                      ? `← ${r.kind} (incoming)`
                      : `${r.kind} → (outgoing)`
                }
              />
              <Tooltip title="Focus on map">
                <IconButton
                  size="small"
                  aria-label="focus relation"
                  onClick={() => actions.onFocus(nodeKey({ kind: "note", id: r.otherID }))}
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
                    onClick={() => actions.onRemoveRelation(r.from, r.to, r.kind)}
                  >
                    <LinkOffIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>
            </ListItem>
          ))}
        </List>
      )}

      <Divider />

      <Box sx={{ display: "flex", gap: 1, flexWrap: "wrap" }}>
        <Button
          size="small"
          variant="outlined"
          startIcon={<AttachFileIcon />}
          component="label"
          disabled={actions.busy}
        >
          Attach file
          <input
            hidden
            multiple
            type="file"
            onChange={(e) => {
              const files = [...(e.target.files ?? [])];
              e.target.value = "";
              if (files.length > 0) actions.onAttach(note.id, files);
            }}
          />
        </Button>
        <Button
          size="small"
          variant="outlined"
          startIcon={<LinkIcon />}
          disabled={actions.busy || candidates.length === 0}
          onClick={() => setPicking(true)}
        >
          Link existing
        </Button>
        <Button
          size="small"
          variant="outlined"
          startIcon={<AddLinkIcon />}
          disabled={actions.busy}
          onClick={() => actions.onAddLink(note.id)}
          data-testid="add-link"
        >
          Add link
        </Button>
        <Button
          size="small"
          variant="outlined"
          startIcon={<GestureIcon />}
          disabled={actions.busy}
          onClick={() => actions.onAddDrawing(note.id)}
          data-testid="add-drawing"
        >
          Draw
        </Button>
      </Box>

      <Typography variant="caption" color="text.secondary">
        ATTACHMENTS ({attachments.length})
      </Typography>
      {attachments.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          Drop a file here, paste from the clipboard, or attach one above.
        </Typography>
      ) : (
        <List dense disablePadding>
          {attachments.map((a) => (
            <ListItem key={a.id} disableGutters sx={{ gap: 1 }}>
              <AttachmentIcon attachment={a} />
              <ListItemText
                primary={attachmentKind(a) === "link" ? linkLabel(a) : a.filename}
                secondary={
                  attachmentKind(a) === "link"
                    ? `${a.provider ?? "link"}${a.site_name ? ` · ${a.site_name}` : ""}`
                    : `${formatBytes(a.size)}${a.width ? ` · ${a.width}×${a.height}` : ""}${
                        a.note_id !== note.id ? " · linked" : ""
                      }`
                }
              />
              {attachmentKind(a) === "link" ? (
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
              ) : attachmentKind(a) === "drawing" ? (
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
                  onClick={() => actions.onFocus(nodeKey(attachmentRef(a.id)))}
                >
                  <CenterFocusStrongIcon fontSize="small" />
                </IconButton>
              </Tooltip>
              {a.note_id !== note.id ? (
                <Tooltip title="Unlink from this note">
                  <span>
                    <IconButton
                      size="small"
                      aria-label="unlink"
                      disabled={actions.busy}
                      onClick={() => actions.onUnlink(a.id, note.id)}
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
            </ListItem>
          ))}
        </List>
      )}

      <PickerDialog
        open={picking}
        title="Link an existing file"
        empty="Every stored file is already on this note."
        onClose={() => setPicking(false)}
        onPick={(attachmentID) => {
          setPicking(false);
          actions.onLink(attachmentID, note.id);
        }}
        items={candidates.map((a) => ({
          key: a.id,
          primary: a.filename,
          secondary: ownerLabel(index, a),
        }))}
      />
    </Box>
  );
}

function AttachmentDetails({
  attachment,
  index,
  pinned,
  actions,
}: {
  attachment: Attachment;
  index: GraphIndex;
  pinned: boolean;
  actions: NodeActions;
}) {
  const [picking, setPicking] = useState(false);
  const usage = notesUsingAttachment(index, attachment.id);
  const candidates = linkableNotesForAttachment(index, attachment.id);
  const kind = attachmentKind(attachment);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
      {kind === "link" ? (
        <LinkDetails attachment={attachment} actions={actions} />
      ) : (
        <>
          {attachment.mime.startsWith("image/") && (
            <Box
              component="img"
              src={api.attachmentURL(attachment.id)}
              alt={attachment.filename}
              sx={{ width: "100%", borderRadius: 1, bgcolor: "background.default" }}
            />
          )}
          {kind === "drawing" && (
            <Button
              size="small"
              variant="outlined"
              startIcon={<EditIcon />}
              disabled={actions.busy}
              onClick={() => actions.onEditDrawing(attachment.id)}
              data-testid="edit-drawing"
            >
              Edit drawing
            </Button>
          )}
        </>
      )}
      <Box sx={{ display: "grid", gridTemplateColumns: "repeat(2, 1fr)", gap: 0.5 }}>
        <Meta label="kind" value={kind} />
        <Meta label="mime" value={attachment.mime} />
        {kind !== "link" && <Meta label="size" value={formatBytes(attachment.size)} />}
        {kind === "link" && <Meta label="provider" value={attachment.provider ?? "link"} />}
        <Meta
          label="pixels"
          value={attachment.width ? `${attachment.width}×${attachment.height}` : "—"}
        />
        {kind !== "link" && <Meta label="scrubbed" value={attachment.scrubbed ? "yes" : "no"} />}
        {kind === "link" && attachment.geo && (
          <Meta label="location" value={`${attachment.geo.lat.toFixed(4)}, ${attachment.geo.lng.toFixed(4)}`} />
        )}
      </Box>

      <Button
        size="small"
        variant="outlined"
        startIcon={<PushPinIcon />}
        disabled={actions.busy}
        onClick={actions.onTogglePin}
      >
        {pinned ? "Unpin position" : "Pin position"}
      </Button>

      <Button
        size="small"
        variant="outlined"
        startIcon={<LinkIcon />}
        disabled={actions.busy || candidates.length === 0}
        onClick={() => setPicking(true)}
      >
        Link to note
      </Button>

      <Button
        size="small"
        variant="outlined"
        color="error"
        startIcon={<DeleteOutlinedIcon />}
        disabled={actions.busy}
        onClick={() => actions.onDeleteAttachment(attachment.id)}
        data-testid="delete-attachment"
      >
        Delete attachment
      </Button>

      <Divider />
      <Typography variant="caption" color="text.secondary">
        USED BY ({usage.linked.length + (usage.owner ? 1 : 0)})
      </Typography>
      <List dense disablePadding>
        {usage.owner && (
          <ListItem disableGutters sx={{ gap: 1 }}>
            <ListItemText primary={usage.owner.title} secondary="owner · privacy origin" />
          </ListItem>
        )}
        {usage.linked.map((n) => (
          <ListItem key={n.id} disableGutters sx={{ gap: 1 }}>
            <ListItemText primary={n.title} secondary={`${n.type} · linked`} />
          </ListItem>
        ))}
      </List>

      <PickerDialog
        open={picking}
        title="Link this file to a note"
        empty="Every note already uses this file."
        onClose={() => setPicking(false)}
        onPick={(noteID) => {
          setPicking(false);
          actions.onLink(attachment.id, noteID);
        }}
        items={candidates.map((n) => ({
          key: n.id,
          primary: n.title,
          secondary: n.type,
        }))}
      />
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
          sx={{ width: "100%", borderRadius: 1, bgcolor: "background.default", maxHeight: 220, objectFit: "cover" }}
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
      <Box sx={{ display: "flex", flexWrap: "wrap", gap: 1 }}>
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
          <Button size="small" onClick={() => window.open(googleMapsURL(attachment.geo!), "_blank", "noopener,noreferrer")}>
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
          referrerPolicy="no-referrer"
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
      }}
    >
      {kind === "link" ? (attachment.provider ?? "LINK").slice(0, 4) : kind === "drawing" ? "DRAW" : (attachment.mime.split("/")[1]?.slice(0, 4) ?? "FILE")}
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

function Meta({ label, value }: { label: string; value: string }) {
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>
        {label}
      </Typography>
      <Typography variant="body2">{value}</Typography>
    </Box>
  );
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

interface NoteRelationRow {
  from: string;
  to: string;
  kind: string;
  direction: "in" | "out";
  title: string;
  otherID: string;
}

// relationsForNote lists stored note↔note edges touching the note. Undirected
// related_to is stored canonically, so either side is labelled as outgoing
// from the note's perspective only when the note is the stored `from`.
function relationsForNote(index: GraphIndex, noteID: string): NoteRelationRow[] {
  const rows: NoteRelationRow[] = [];
  for (const edge of index.edges) {
    if (edge.from.kind !== "note" || edge.to.kind !== "note") continue;
    if (edge.from.id === noteID) {
      rows.push({
        from: edge.from.id,
        to: edge.to.id,
        kind: edge.kind,
        direction: "out",
        title: index.notes.get(edge.to.id)?.title ?? edge.to.id,
        otherID: edge.to.id,
      });
    } else if (edge.to.id === noteID) {
      rows.push({
        from: edge.from.id,
        to: edge.to.id,
        kind: edge.kind,
        direction: "in",
        title: index.notes.get(edge.from.id)?.title ?? edge.from.id,
        otherID: edge.from.id,
      });
    }
  }
  return rows;
}
