import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import { ListPicker, type PickerItem } from "./ListPicker";

interface Props {
  open: boolean;
  title: string;
  options: PickerItem[];
  onPick: (key: string) => void;
  onClose: () => void;
}

// Small dialog wrapper around the shared ListPicker keyboard contract, used
// for ambiguous wiki targets and for inserting a wiki link in the body editor.
export function WikiLinkPickerDialog({ open, title, options, onPick, onClose }: Props) {
  return (
    <Dialog
      open={open}
      onClose={onClose}
      fullWidth
      maxWidth="xs"
      data-testid="wiki-picker-dialog"
    >
      <DialogTitle>{title}</DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <ListPicker
          open={open}
          bare
          singleLine
          items={options}
          placeholder="filter notes…"
          emptyText="No matching notes"
          onPick={onPick}
          onClose={onClose}
        />
      </DialogContent>
    </Dialog>
  );
}
