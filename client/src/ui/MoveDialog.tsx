import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import { ListPicker, type PickerItem } from "./ListPicker";

export interface MoveCandidate {
  id: string;
  title: string;
}

interface Props {
  open: boolean;
  candidates: MoveCandidate[];
  onPick: (id: string) => void;
  onClose: () => void;
}

// Parent picker for move/relate-style dialogs. Candidates are pre-filtered by
// the caller (no self, no descendants); typing filters the rest.
export function MoveDialog({ open, candidates, onPick, onClose }: Props) {
  const items: PickerItem[] = candidates.map((c) => ({
    key: c.id,
    primary: c.title,
    meta: "note",
  }));

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>Move under…</DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <ListPicker
          bare
          open={open}
          items={items}
          placeholder="filter notes…"
          emptyText="No eligible parents"
          onPick={onPick}
          onClose={onClose}
        />
      </DialogContent>
    </Dialog>
  );
}
