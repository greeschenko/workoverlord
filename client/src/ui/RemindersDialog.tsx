import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";
import CloseIcon from "@mui/icons-material/Close";
import NotificationsActiveIcon from "@mui/icons-material/NotificationsActive";
import SnoozeIcon from "@mui/icons-material/Snooze";
import type { Reminder } from "../api/types";
import {
  SNOOZE_MINUTES,
  formatReminderDue,
  visibleReminders,
  type ReminderState,
} from "../reminders/state";

export type ReminderPermission = NotificationPermission | "unsupported";

interface Props {
  open: boolean;
  onClose: () => void;
  reminders: Reminder[];
  state: ReminderState;
  permission: ReminderPermission;
  onEnableNotifications: () => void;
  onSnooze: (key: string) => void;
  onFocus: (noteID: string) => void;
}

function dueColor(reminder: Reminder): "error" | "warning" | "default" {
  if (reminder.overdue) return "error";
  if (reminder.minutes_until_due <= 60) return "warning";
  return "default";
}

// Reminder center: lists overdue/upcoming tasks derived by GET /reminders,
// shows browser notification permission, and offers local snooze/focus.
// Snoozes and notification dedupe live in localStorage; the server projection
// stays read-only and derived.
export function RemindersDialog({
  open,
  onClose,
  reminders,
  state,
  permission,
  onEnableNotifications,
  onSnooze,
  onFocus,
}: Props) {
  const now = Date.now();
  const visible = visibleReminders(reminders, state, now);
  return (
    <Dialog
      open={open}
      onClose={onClose}
      fullWidth
      maxWidth="sm"
      data-testid="reminders-dialog"
    >
      <DialogTitle sx={{ display: "flex", alignItems: "center", gap: 1 }}>
        <Box component="span" sx={{ flex: 1 }}>
          Reminders
        </Box>
        <IconButton size="small" onClick={onClose} aria-label="close reminders">
          <CloseIcon fontSize="small" />
        </IconButton>
      </DialogTitle>
      <DialogContent dividers sx={{ minHeight: 260 }}>
        <Box sx={{ display: "flex", alignItems: "center", gap: 1, mb: 1 }}>
          {permission === "granted" && (
            <Typography variant="body2" color="text.secondary" data-testid="reminder-permission">
              Browser notifications enabled for due tasks.
            </Typography>
          )}
          {permission === "default" && (
            <>
              <Typography variant="body2" color="text.secondary" sx={{ flex: 1 }}>
                In-app reminders work now; browser notifications also pop up while
                the app is open.
              </Typography>
              <Button
                size="small"
                variant="outlined"
                startIcon={<NotificationsActiveIcon />}
                onClick={onEnableNotifications}
                data-testid="reminder-enable"
              >
                Enable notifications
              </Button>
            </>
          )}
          {permission === "denied" && (
            <Typography variant="body2" color="text.secondary" data-testid="reminder-permission">
              Browser notifications are blocked in browser settings.
            </Typography>
          )}
          {permission === "unsupported" && (
            <Typography variant="body2" color="text.secondary" data-testid="reminder-permission">
              Browser notifications are not supported in this browser.
            </Typography>
          )}
        </Box>
        {visible.length === 0 ? (
          <Alert severity="success" data-testid="reminder-empty">
            No due or upcoming task reminders. Overdue tasks and deadlines in
            the next 24 hours appear here.
          </Alert>
        ) : (
          <List dense disablePadding>
            {visible.map((reminder) => (
              <ListItem
                key={reminder.key}
                data-testid="reminder-row"
                data-reminder-key={reminder.key}
                disableGutters
                sx={{ gap: 1, py: 0.75, flexWrap: "wrap", alignItems: "center" }}
              >
                <ListItemText
                  sx={{ minWidth: 220, flex: 1 }}
                  primary={
                    <Box sx={{ display: "flex", alignItems: "center", gap: 0.75, flexWrap: "wrap" }}>
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>
                        {reminder.title}
                      </Typography>
                      <Chip
                        size="small"
                        color={dueColor(reminder)}
                        label={formatReminderDue(reminder, now)}
                      />
                      {reminder.blocked && (
                        <Chip size="small" variant="outlined" label="blocked" />
                      )}
                    </Box>
                  }
                  secondary={
                    <Box component="span" sx={{ display: "block", color: "text.secondary" }}>
                      {reminder.status}
                      {reminder.tags && reminder.tags.length > 0
                        ? ` · ${reminder.tags.map((tag) => `#${tag}`).join(" ")}`
                        : ""}
                      {` · due ${new Date(reminder.due_at).toLocaleString()}`}
                    </Box>
                  }
                />
                <Button
                  size="small"
                  variant="outlined"
                  onClick={() => onFocus(reminder.note_id)}
                  data-testid="reminder-focus"
                >
                  Focus
                </Button>
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={<SnoozeIcon />}
                  onClick={() => onSnooze(reminder.key)}
                  data-testid="reminder-snooze"
                >
                  Snooze {SNOOZE_MINUTES}m
                </Button>
              </ListItem>
            ))}
          </List>
        )}
        <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 2 }}>
          Reminders are derived from task due dates. Snooze and notification
          dedupe are stored in this browser; notifications fire while the app
          is open (background Web Push is not configured).
        </Typography>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}
