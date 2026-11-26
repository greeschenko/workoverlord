import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";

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

// Parent picker for the move command. Candidates exclude the note itself and
// its descendants (a cycle the server would reject).
export function MoveDialog({ open, candidates, onPick, onClose }: Props) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>Move under…</DialogTitle>
      <DialogContent dividers sx={{ p: 0, maxHeight: 420 }}>
        {candidates.length === 0 ? (
          <Box sx={{ p: 2 }}>
            <Typography variant="body2" color="text.secondary">
              No eligible parents.
            </Typography>
          </Box>
        ) : (
          <List dense disablePadding>
            {candidates.map((c) => (
              <ListItemButton key={c.id} onClick={() => onPick(c.id)}>
                <ListItemText primary={c.title} />
              </ListItemButton>
            ))}
          </List>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
      </DialogActions>
    </Dialog>
  );
}
