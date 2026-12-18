import { useEffect, useRef, useState } from "react";
import Button from "@mui/material/Button";
import CheckIcon from "@mui/icons-material/Check";
import ContentCopyIcon from "@mui/icons-material/ContentCopy";
import { copyText } from "../clipboard";

interface Props {
  /** Plain text to copy; empty disables the button. */
  text: string;
  label?: string;
  testId?: string;
  onCopied?: () => void;
}

// Copies the plain-text projection of a note body and briefly reports success
// on the button itself.
export function CopyBodyButton({ text, label = "Copy text", testId, onCopied }: Props) {
  const [state, setState] = useState<"idle" | "copied" | "error">("idle");
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    setState("idle");
  }, [text]);
  useEffect(
    () => () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    },
    [],
  );

  const resetLater = () => {
    if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    timerRef.current = window.setTimeout(() => {
      timerRef.current = null;
      setState("idle");
    }, 1600);
  };

  const click = async () => {
    if (!text) return;
    try {
      await copyText(text);
      setState("copied");
      onCopied?.();
    } catch {
      setState("error");
    }
    resetLater();
  };

  return (
    <Button
      size="small"
      variant="outlined"
      data-testid={testId}
      disabled={!text}
      startIcon={state === "copied" ? <CheckIcon /> : <ContentCopyIcon />}
      onClick={(event) => {
        event.stopPropagation();
        void click();
      }}
      onPointerDown={(event) => event.stopPropagation()}
      sx={{ textTransform: "none", minWidth: 0 }}
    >
      {state === "copied" ? "Copied" : state === "error" ? "Copy failed" : label}
    </Button>
  );
}
