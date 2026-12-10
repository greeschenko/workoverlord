import AppBar from "@mui/material/AppBar";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import IconButton from "@mui/material/IconButton";
import Toolbar from "@mui/material/Toolbar";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";
import AutoFixHighIcon from "@mui/icons-material/AutoFixHigh";
import CenterFocusStrongIcon from "@mui/icons-material/CenterFocusStrong";
import RefreshIcon from "@mui/icons-material/Refresh";
import SaveAltIcon from "@mui/icons-material/SaveAlt";

interface Props {
  etag?: string;
  busy: boolean;
  onArrange: () => void;
  onFit: () => void;
  onReload: () => void;
  onBackup: () => void;
}

export function AppToolbar({ etag, busy, onArrange, onFit, onReload, onBackup }: Props) {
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
        <Tooltip title="Download a backup of the database and attachments">
          <Button
            startIcon={<SaveAltIcon />}
            onClick={onBackup}
            disabled={busy}
            data-testid="backup"
          >
            Backup
          </Button>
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
