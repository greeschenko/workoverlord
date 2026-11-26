import Box from "@mui/material/Box";
import Chip from "@mui/material/Chip";
import Divider from "@mui/material/Divider";
import Drawer from "@mui/material/Drawer";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";
import CloseIcon from "@mui/icons-material/Close";
import { api } from "../api/client";
import type { Attachment, Note } from "../api/types";
import type { GraphIndex } from "../model/graph";
import { parseNodeKey } from "../model/graph";

interface Props {
  index: GraphIndex;
  selected: string | null;
  onClose: () => void;
}

// Read-only detail panel for the selected node. Editing arrives with the Vim
// engine; this stage proves the data the map needs is already available.
export function NodeDrawer({ index, selected, onClose }: Props) {
  const ref = selected ? parseNodeKey(selected) : null;
  const note = ref?.kind === "note" ? index.notes.get(ref.id) : undefined;
  const attachment = ref?.kind === "attachment" ? index.attachments.get(ref.id) : undefined;

  return (
    <Drawer
      anchor="right"
      open={!!ref}
      onClose={onClose}
      slotProps={{ paper: { sx: { width: 380, p: 2 } } }}
    >
      <Box sx={{ display: "flex", alignItems: "flex-start", gap: 1, mb: 1 }}>
        <Typography
          variant="subtitle1"
          sx={{ fontWeight: 700, flex: 1, wordBreak: "break-word", lineHeight: 1.3 }}
        >
          {note?.title ?? attachment?.filename ?? "Node"}
        </Typography>
        <IconButton size="small" onClick={onClose} aria-label="close">
          <CloseIcon fontSize="small" />
        </IconButton>
      </Box>
      {note && <NoteDetails note={note} index={index} />}
      {attachment && <AttachmentDetails attachment={attachment} index={index} />}
    </Drawer>
  );
}

function NoteDetails({ note, index }: { note: Note; index: GraphIndex }) {
  const attachments = index.attachmentsByNote.get(note.id) ?? [];
  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
      <Box sx={{ display: "flex", gap: 0.5, flexWrap: "wrap" }}>
        <Chip size="small" label={note.type} color="primary" variant="outlined" />
        <Chip size="small" label={note.privacy} variant="outlined" />
        {(note.tags ?? []).map((tag) => (
          <Chip key={tag} size="small" label={`#${tag}`} />
        ))}
      </Box>

      {note.task && (
        <Box sx={{ display: "grid", gridTemplateColumns: "repeat(2, 1fr)", gap: 0.5 }}>
          <Meta label="status" value={note.task.status} />
          <Meta label="importance" value={String(note.task.importance)} />
          <Meta label="effort" value={`${note.task.effort_min} min`} />
          <Meta label="due" value={note.task.due_at ? new Date(note.task.due_at).toLocaleString() : "—"} />
        </Box>
      )}

      {note.body && (
        <Box
          component="pre"
          sx={{
            m: 0,
            p: 1.5,
            bgcolor: "background.default",
            borderRadius: 1,
            whiteSpace: "pre-wrap",
            fontFamily: "inherit",
            fontSize: 12,
            maxHeight: 260,
            overflow: "auto",
          }}
        >
          {note.body}
        </Box>
      )}

      <Divider />
      <Typography variant="caption" color="text.secondary">
        ATTACHMENTS ({attachments.length})
      </Typography>
      {attachments.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          none
        </Typography>
      ) : (
        <List dense disablePadding>
          {attachments.map((a) => (
            <ListItem key={a.id} disableGutters sx={{ gap: 1 }}>
              {a.mime.startsWith("image/") ? (
                <Box
                  component="img"
                  src={api.attachmentURL(a.id)}
                  alt={a.filename}
                  sx={{ width: 40, height: 40, objectFit: "cover", borderRadius: 1 }}
                />
              ) : (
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
                  }}
                >
                  {a.mime.split("/")[1]?.slice(0, 4).toUpperCase() ?? "FILE"}
                </Box>
              )}
              <ListItemText
                primary={a.filename}
                secondary={`${formatBytes(a.size)}${a.width ? ` · ${a.width}×${a.height}` : ""}${
                  a.note_id !== note.id ? " · linked" : ""
                }`}
              />
            </ListItem>
          ))}
        </List>
      )}
    </Box>
  );
}

function AttachmentDetails({ attachment, index }: { attachment: Attachment; index: GraphIndex }) {
  const noteIDs = new Set<string>([attachment.note_id]);
  for (const e of index.edges) {
    if (e.kind === "attached_to" && e.from.kind === "attachment" && e.from.id === attachment.id && e.to.kind === "note") {
      noteIDs.add(e.to.id);
    }
  }
  const notes = [...noteIDs].map((id) => index.notes.get(id)).filter((n): n is Note => !!n);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
      {attachment.mime.startsWith("image/") && (
        <Box
          component="img"
          src={api.attachmentURL(attachment.id)}
          alt={attachment.filename}
          sx={{ width: "100%", borderRadius: 1, bgcolor: "background.default" }}
        />
      )}
      <Box sx={{ display: "grid", gridTemplateColumns: "repeat(2, 1fr)", gap: 0.5 }}>
        <Meta label="mime" value={attachment.mime} />
        <Meta label="size" value={formatBytes(attachment.size)} />
        <Meta label="pixels" value={attachment.width ? `${attachment.width}×${attachment.height}` : "—"} />
        <Meta label="scrubbed" value={attachment.scrubbed ? "yes" : "no"} />
      </Box>
      <Divider />
      <Typography variant="caption" color="text.secondary">
        USED BY ({notes.length})
      </Typography>
      <List dense disablePadding>
        {notes.map((n) => (
          <ListItem key={n.id} disableGutters>
            <ListItemText primary={n.title} secondary={n.type} />
          </ListItem>
        ))}
      </List>
    </Box>
  );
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
