import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import { ListPicker, type PickerItem } from "./ListPicker";

export type RelatableKind = "part_of" | "depends_on" | "derived_from" | "related_to";

export const RELATION_KINDS: { key: RelatableKind; primary: string; secondary: string }[] = [
  { key: "part_of", primary: "part_of", secondary: "belongs under the target (DAG parent)" },
  { key: "depends_on", primary: "depends_on", secondary: "this note is blocked until the target is done" },
  { key: "derived_from", primary: "derived_from", secondary: "this note came from the target" },
  { key: "related_to", primary: "related_to", secondary: "loose undirected association" },
];

export interface RelationTarget {
  id: string;
  title: string;
}

interface Props {
  open: boolean;
  sourceTitle: string;
  kind: RelatableKind | null;
  targets: RelationTarget[];
  onPickKind: (kind: RelatableKind) => void;
  onPickTarget: (id: string) => void;
  onClose: () => void;
}

// Two-step relation picker: kind first, then the target note. Targets are
// pre-filtered by the caller (self and, for part_of, the subtree are invalid).
export function RelateDialog({
  open,
  sourceTitle,
  kind,
  targets,
  onPickKind,
  onPickTarget,
  onClose,
}: Props) {
  const items: PickerItem[] = kind
    ? targets.map((t) => ({ key: t.id, primary: t.title, meta: "note" }))
    : RELATION_KINDS.map((k) => ({ key: k.key, primary: k.primary, secondary: k.secondary }));

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle sx={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
        {kind ? `Relate “${sourceTitle}” · ${kind}` : `Relate “${sourceTitle}”`}
      </DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <ListPicker
          key={kind ?? "kind"}
          bare
          open={open}
          items={items}
          placeholder={kind ? "filter notes…" : "filter relation kinds…"}
          emptyText={kind ? "No eligible notes" : "No matching kind"}
          onPick={(key) => {
            if (kind) onPickTarget(key);
            else onPickKind(key as RelatableKind);
          }}
          onClose={onClose}
        />
      </DialogContent>
    </Dialog>
  );
}
