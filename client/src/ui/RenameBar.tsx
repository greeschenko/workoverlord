import { useEffect, useRef } from "react";
import Box from "@mui/material/Box";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";

interface Props {
  value: string;
  onChange: (value: string) => void;
  onSubmit: () => void;
  onCancel: () => void;
  label?: string;
}

// Vim-style single-line editor above the status bar (rename, tags). While it
// is focused the input is the keyboard owner, so the engine never sees the
// typing.
export function RenameBar({ value, onChange, onSubmit, onCancel, label = "rename" }: Props) {
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    inputRef.current?.focus();
    inputRef.current?.select();
  }, []);

  return (
    <Box
      sx={{
        display: "flex",
        alignItems: "center",
        gap: 1.5,
        px: 1.5,
        py: 0.75,
        flexShrink: 0,
        borderTop: 1,
        borderColor: "divider",
        bgcolor: "background.paper",
      }}
    >
      <Typography variant="caption" sx={{ fontFamily: "monospace", color: "warning.main" }}>
        {label}
      </Typography>
      <TextField
        inputRef={inputRef}
        size="small"
        fullWidth
        placeholder={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            onSubmit();
          } else if (e.key === "Escape") {
            e.preventDefault();
            onCancel();
          }
        }}
      />
      <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: "nowrap" }}>
        Enter save · Esc cancel
      </Typography>
    </Box>
  );
}
