import { useEffect, useRef } from "react";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import Typography from "@mui/material/Typography";
import { EditorView, basicSetup } from "codemirror";
import { markdown } from "@codemirror/lang-markdown";
import { vim, Vim } from "@replit/codemirror-vim";

interface Props {
  open: boolean;
  title: string;
  body: string;
  busy: boolean;
  onSave: (body: string) => void;
  onClose: () => void;
}

// Markdown body editor: CodeMirror 6 with the vim keymap. Escape belongs to
// vim (leaving insert mode), so the dialog deliberately ignores Esc and closes
// through Cancel / the backdrop. Ex commands: :w saves, :q closes, :wq does
// both.
export function BodyEditorDialog({ open, title, body, busy, onSave, onClose }: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const saveRef = useRef(onSave);
  const closeRef = useRef(onClose);
  const bodyRef = useRef(body);
  saveRef.current = onSave;
  closeRef.current = onClose;
  bodyRef.current = body;

  // Register the ex commands once; refs keep them pointing at the live
  // dialog's callbacks.
  useEffect(() => {
    const save = () => {
      saveRef.current(viewRef.current?.state.doc.toString() ?? bodyRef.current);
    };
    Vim.defineEx("write", "w", save);
    Vim.defineEx("quit", "q", () => closeRef.current());
    Vim.defineEx("wq", "wq", () => {
      save();
      closeRef.current();
    });
    return () => {
      const noop = () => {};
      Vim.defineEx("write", "w", noop);
      Vim.defineEx("quit", "q", noop);
      Vim.defineEx("wq", "wq", noop);
    };
  }, []);

  useEffect(() => {
    if (!open || !hostRef.current) return;
    const view = new EditorView({
      doc: body,
      extensions: [
        basicSetup,
        markdown(),
        vim(),
        EditorView.theme({
          "&": { fontSize: "13px", height: "100%" },
          ".cm-scroller": { overflow: "auto" },
        }),
      ],
      parent: hostRef.current,
    });
    viewRef.current = view;
    view.focus();
    return () => {
      view.destroy();
      viewRef.current = null;
    };
  }, [open, body]);

  return (
    <Dialog
      open={open}
      onClose={(_event, reason) => {
        // Escape belongs to vim (leaving insert mode), not to the dialog.
        if (reason !== "escapeKeyDown") onClose();
      }}
      fullWidth
      maxWidth="md"
    >
      <DialogTitle sx={{ display: "flex", alignItems: "baseline", gap: 1.5 }}>
        <Box component="span" sx={{ flex: 1, overflow: "hidden", textOverflow: "ellipsis" }}>
          {title}
        </Box>
        <Typography variant="caption" color="text.secondary">
          markdown · vim mode
        </Typography>
      </DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <Box ref={hostRef} sx={{ height: "55vh", "& .cm-editor": { height: "100%" } }} />
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        <Button
          variant="contained"
          disabled={busy}
          onClick={() => onSave(viewRef.current?.state.doc.toString() ?? body)}
        >
          Save
        </Button>
      </DialogActions>
    </Dialog>
  );
}
