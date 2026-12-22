import { useState } from "react";
import AppBar from "@mui/material/AppBar";
import Badge from "@mui/material/Badge";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import IconButton from "@mui/material/IconButton";
import Menu from "@mui/material/Menu";
import MenuItem from "@mui/material/MenuItem";
import Toolbar from "@mui/material/Toolbar";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import AutoFixHighIcon from "@mui/icons-material/AutoFixHigh";
import ChatBubbleOutlineIcon from "@mui/icons-material/ChatBubbleOutlineOutlined";
import NotificationsNoneIcon from "@mui/icons-material/NotificationsNone";
import CenterFocusStrongIcon from "@mui/icons-material/CenterFocusStrong";
import FileDownloadIcon from "@mui/icons-material/FileDownload";
import FileUploadIcon from "@mui/icons-material/FileUpload";
import RefreshIcon from "@mui/icons-material/Refresh";
import SaveAltIcon from "@mui/icons-material/SaveAlt";
import FolderOpenIcon from "@mui/icons-material/FolderOpen";
import type { BackupStatus } from "../api/types";

function backupTooltip(status?: BackupStatus | null): string {
  if (!status) return "Download a backup of the database and attachments";
  const lines = ["Download a backup of the database and attachments"];
  if (!status.enabled) {
    lines.push("Automatic backups disabled (BACKUP_INTERVAL_HOURS=0)");
  } else {
    lines.push(`Automatic backups every ${status.interval_hours}h (keep ${status.keep || "all"})`);
  }
  if (status.last_backup_at) {
    lines.push(`Last automatic backup: ${new Date(status.last_backup_at).toLocaleString()}`);
  } else if (status.enabled) {
    lines.push("No automatic backup yet");
  }
  if (status.last_error) lines.push(`Last backup error: ${status.last_error}`);
  return lines.join("\n");
}

interface Props {
  etag?: string;
  backupStatus?: BackupStatus | null;
  busy: boolean;
  onArrange: () => void;
  onFit: () => void;
  onReload: () => void;
  onBackup: () => void;
  onBackups: () => void;
  reminderCount: number;
  onReminders: () => void;
  onExport: (format: "markdown" | "json") => void;
  onImport: () => void;
  onChat: () => void;
}

export function AppToolbar({
  etag,
  backupStatus,
  busy,
  onArrange,
  onFit,
  onReload,
  onBackup,
  onBackups,
  reminderCount,
  onReminders,
  onExport,
  onImport,
  onChat,
}: Props) {
  const [exportAnchor, setExportAnchor] = useState<HTMLElement | null>(null);
  const closeExport = () => setExportAnchor(null);

  return (
    <AppBar
      position="static"
      elevation={0}
      color="transparent"
      sx={{ borderBottom: 1, borderColor: "divider", bgcolor: "background.paper" }}
    >
      <Toolbar variant="dense" sx={{ gap: 1 }}>
        <Typography variant="subtitle1" sx={{ fontWeight: 700, mr: 2, letterSpacing: 0.3 }}>
          WorkOverlord
        </Typography>
        <Box sx={{ flex: 1 }} />
        <Typography variant="caption" color="text.secondary" sx={{ mr: 1, fontFamily: "monospace" }}>
          {etag ? `graph ${etag}` : ""}
        </Typography>
        <Button startIcon={<AutoFixHighIcon />} onClick={onArrange} disabled={busy}>
          Arrange
        </Button>
        <Button startIcon={<CenterFocusStrongIcon />} onClick={onFit} disabled={busy}>
          Fit
        </Button>
        <Tooltip title={<span style={{ whiteSpace: "pre-line" }}>{backupTooltip(backupStatus)}</span>}>
          <Button
            startIcon={<SaveAltIcon />}
            onClick={onBackup}
            disabled={busy}
            data-testid="backup"
          >
            Backup
          </Button>
        </Tooltip>
        <Tooltip title="Manage backup archives (list, verify, download, delete)">
          <IconButton size="small" onClick={onBackups} disabled={busy} data-testid="backups">
            <FolderOpenIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        <Button
          startIcon={<FileDownloadIcon />}
          onClick={(event) => setExportAnchor(event.currentTarget)}
          disabled={busy}
          data-testid="export"
        >
          Export
        </Button>
        <Menu anchorEl={exportAnchor} open={!!exportAnchor} onClose={closeExport}>
          <MenuItem
            data-testid="export-markdown"
            onClick={() => {
              closeExport();
              onExport("markdown");
            }}
          >
            Markdown archive (.zip, full copy)
          </MenuItem>
          <MenuItem
            data-testid="export-json"
            onClick={() => {
              closeExport();
              onExport("json");
            }}
          >
            JSON graph (.json, no attachment bytes)
          </MenuItem>
        </Menu>
        <Tooltip title="Import a portable Markdown/JSON export">
          <Button
            startIcon={<FileUploadIcon />}
            onClick={onImport}
            disabled={busy}
            data-testid="import"
          >
            Import
          </Button>
        </Tooltip>
        <Tooltip title="Chat with the WorkOverlord agent (OpenCode)">
          <Button
            startIcon={<ChatBubbleOutlineIcon />}
            onClick={onChat}
            disabled={busy}
            data-testid="chat"
          >
            Chat
          </Button>
        </Tooltip>
        <Tooltip title="Reminders: overdue and upcoming tasks">
          <IconButton
            size="small"
            aria-label="Reminders"
            onClick={onReminders}
            data-testid="reminders"
            data-reminder-count={reminderCount}
          >
            <Badge badgeContent={reminderCount} color="error" max={99}>
              <NotificationsNoneIcon fontSize="small" />
            </Badge>
          </IconButton>
        </Tooltip>
        <Tooltip title="Reload snapshot">
          <span>
            <IconButton size="small" onClick={onReload} disabled={busy}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>
      </Toolbar>
    </AppBar>
  );
}
