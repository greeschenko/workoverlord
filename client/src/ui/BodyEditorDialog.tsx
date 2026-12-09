import { useCallback, useEffect, useRef } from "react";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import Typography from "@mui/material/Typography";
import { EditorView, basicSetup } from "codemirror";
import { markdown } from "@codemirror/lang-markdown";
import { getCM, vim, Vim } from "@replit/codemirror-vim";
import { workoverlordTheme } from "./codemirrorTheme";
import { selectedTextHighlight } from "./selectionHighlight";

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
//
// The editor is created from a callback ref, not from an effect: MUI Dialog
// mounts its children through the transition after the parent's effects run,
// so a ref read inside useEffect is still nil and the editor never appeared.
export function BodyEditorDialog({ open, title, body, busy, onSave, onClose }: Props) {
  const viewRef = useRef<EditorView | null>(null);
  const bodyRef = useRef(body);
  bodyRef.current = body;
  const saveRef = useRef(onSave);
  const closeRef = useRef(onClose);
  saveRef.current = onSave;
  closeRef.current = onClose;

  const destroy = useCallback(() => {
    viewRef.current?.destroy();
    viewRef.current = null;
  }, []);

  const attachHost = useCallback(
    (el: HTMLDivElement | null) => {
      if (!el) {
        destroy();
        return;
      }
      destroy();
      const view = new EditorView({
        doc: bodyRef.current,
        extensions: [
          basicSetup,
          markdown(),
          // Show the vim mode line (-- INSERT -- / -- NORMAL --).
          vim({ status: true }),
          selectedTextHighlight,
          workoverlordTheme,
        ],
        parent: el,
      });
      viewRef.current = view;
      view.focus();
      // A body editor exists to type: start in insert mode. Vim users press
      // Esc to reach normal mode for motions.
      const cm = getCM(view);
      if (cm) Vim.handleKey(cm, "i", "user");
      view.focus();
    },
    [destroy],
  );

  // Register ex commands once; refs keep them pointing at the live dialog.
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
          markdown · vim (i insert · Esc normal)
        </Typography>
      </DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <Box
          ref={attachHost}
          sx={{ height: "55vh", "& .cm-editor": { height: "100%" }, "& .cm-content": { minHeight: "100%" } }}
        />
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
