import { createTheme } from "@mui/material/styles";

// Compact, dark, keyboard-first: MUI supplies the ready-made overlays
// (drawer, dialogs, menus), the canvas supplies the visuals.
export const theme = createTheme({
  palette: {
    mode: "dark",
    background: { default: "#0f131a", paper: "#161c26" },
    primary: { main: "#7aa2f7" },
    secondary: { main: "#9ece6a" },
    divider: "#26303f",
    text: { primary: "#d5deeb", secondary: "#8b98ab" },
  },
  typography: {
    fontFamily: '"Inter", "Segoe UI", system-ui, sans-serif',
    fontSize: 13,
  },
  shape: { borderRadius: 8 },
  components: {
    MuiButton: { defaultProps: { size: "small", disableElevation: true } },
    MuiToolbar: { styleOverrides: { root: { minHeight: 48 } } },
  },
});
