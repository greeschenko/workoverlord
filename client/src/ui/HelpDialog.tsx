import Box from "@mui/material/Box";
import Dialog from "@mui/material/Dialog";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import Divider from "@mui/material/Divider";
import Typography from "@mui/material/Typography";

interface Props {
  open: boolean;
  onClose: () => void;
}

const GROUPS: { title: string; rows: [string, string][] }[] = [
  {
    title: "Navigation",
    rows: [
      ["h j k l", "move the selection"],
      ["3j, 10k", "counts multiply the step"],
      ["gg / G", "first / last root"],
      ["zz / Enter", "centre the selection"],
      ["n / N", "next / previous search match"],
      ["Esc", "close the panel, then clear the selection"],
    ],
  },
  {
    title: "View & camera",
    rows: [
      ["+ / =", "zoom in"],
      ["-", "zoom out"],
      ["0", "reset zoom"],
      ["Arrow keys", "pan the map"],
      ["f", "fit to content"],
      ["Ctrl+a", "arrange (selection subtree, or the whole map)"],
      ["R", "reload the snapshot"],
      ["🔒", "privacy lock: amber local-ai, red cloud-forbidden"],
    ],
  },
  {
    title: "Panel & search",
    rows: [
      ["Space / double-click", "toggle the details panel"],
      ["/", "search (Enter opens details and centres)"],
      ["?", "this help"],
    ],
  },
  {
    title: "Editing",
    rows: [
      ["i", "rename"],
      ["t", "edit tags"],
      ["a", "task attributes (status, importance, effort, due, recurrence)"],
      ["e", "edit the markdown body"],
      ["p", "preview the formatted body"],
      ["o / O / Tab", "new sibling / root / child"],
      ["dd", "delete (undo with u)"],
      ["m", "move under…"],
      ["L", "relate… (kind, then target)"],
      ["gp / gd / gr / gf", "relate part_of / depends_on / related_to / derived_from"],
      ["P", "note properties (type & privacy)"],
      ["u", "undo the last edit"],
    ],
  },
  {
    title: "Scheduler",
    rows: [
      ["W", "what should I do now?"],
      ["x / X / C", "start or finish / defer / cancel work session"],
      ["gn", "next action for the selected goal"],
      ["gi", "convert task to info"],
    ],
  },
  {
    title: "AI (when configured)",
    rows: [
      ["I", "ask AI for proposals"],
      ["context preview", "exactly which notes the tier may see"],
    ],
  },
  {
    title: "Data",
    rows: [
      ["B", "download a backup archive (database + attachments)"],
    ],
  },
  {
    title: "Selection & position",
    rows: [
      ["V", "select the current subtree"],
      ["S", "pin/unpin position (survives arrange)"],
      ["M", "position mode: hjkl 24px, HJKL 120px"],
      ["Esc / M", "leave position mode"],
    ],
  },
  {
    title: "Lists (search, palette, pickers)",
    rows: [
      ["type", "filter the list"],
      ["Ctrl+j / Ctrl+k", "move the highlight"],
      ["Ctrl+o / Enter", "confirm"],
      ["Esc", "cancel"],
    ],
  },
];

export function HelpDialog({ open, onClose }: Props) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md">
      <DialogTitle>Keyboard shortcuts</DialogTitle>
      <DialogContent dividers sx={{ maxHeight: "70vh" }}>
        <Box sx={{ columns: { xs: 1, md: 2 }, columnGap: 4 }}>
          {GROUPS.map((group) => (
            <Box key={group.title} sx={{ breakInside: "avoid", mb: 2 }}>
              <Typography variant="subtitle2" sx={{ mb: 0.5, color: "primary.main" }}>
                {group.title}
              </Typography>
              {group.rows.map(([keys, action]) => (
                <Box key={keys} sx={{ display: "flex", gap: 1.5, py: 0.25 }}>
                  <Typography
                    component="span"
                    variant="body2"
                    sx={{ fontFamily: "monospace", minWidth: 130, color: "text.primary" }}
                  >
                    {keys}
                  </Typography>
                  <Typography component="span" variant="body2" color="text.secondary">
                    {action}
                  </Typography>
                </Box>
              ))}
              <Divider sx={{ mt: 1 }} />
            </Box>
          ))}
        </Box>
      </DialogContent>
    </Dialog>
  );
}
