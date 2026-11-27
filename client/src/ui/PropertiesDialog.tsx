import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import type { Note } from "../api/types";
import { ListPicker, type PickerItem } from "./ListPicker";

export const NOTE_TYPES: { value: string; label: string; description: string }[] = [
  { value: "info", label: "info", description: "plain knowledge note" },
  { value: "task", label: "task", description: "actionable; installs/preserves task attributes" },
  { value: "goal", label: "goal", description: "outcome with actionable descendants" },
  { value: "plan", label: "plan", description: "structural grouping" },
  { value: "intent", label: "intent", description: "something you intend to do" },
];

export const PRIVACY_SCOPES: { value: string; label: string; description: string }[] = [
  { value: "public", label: "public", description: "any AI tier may see it" },
  { value: "local-ai", label: "local-ai", description: "local models only" },
  { value: "cloud-forbidden", label: "cloud-forbidden", description: "never leaves the device" },
];

interface Props {
  open: boolean;
  note: Note | null;
  onPickType: (noteType: string) => void;
  onPickPrivacy: (privacy: string) => void;
  onClose: () => void;
}

// Properties picker: the full closed type set plus privacy scopes. Tasks are
// guarded server-side when leaving the task type with graph edges.
export function PropertiesDialog({ open, note, onPickType, onPickPrivacy, onClose }: Props) {
  const items: PickerItem[] = [];
  for (const type of NOTE_TYPES) {
    const current = note?.type === type.value;
    items.push({
      key: `type:${type.value}`,
      primary: `type · ${type.label}`,
      secondary: current ? "current" : type.description,
      meta: "type",
      keywords: `type ${type.value}`,
    });
  }
  for (const privacy of PRIVACY_SCOPES) {
    const current = note?.privacy === privacy.value;
    items.push({
      key: `privacy:${privacy.value}`,
      primary: `privacy · ${privacy.label}`,
      secondary: current ? "current" : privacy.description,
      meta: "privacy",
      keywords: `privacy ${privacy.value}`,
    });
  }

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
        Properties — {note?.title ?? "note"}
      </DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <ListPicker
          bare
          open={open}
          items={items}
          placeholder="filter types and privacy scopes…"
          emptyText="No matching property"
          onClose={onClose}
          onPick={(key) => {
            const [kind, value] = key.split(":");
            if (kind === "type") onPickType(value);
            else onPickPrivacy(value);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}
