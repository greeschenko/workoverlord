import { useEffect } from "react";

export interface AppShortcuts {
  onEscape: () => void;
  onArrange: () => void;
  onFit: () => void;
}

export function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  const tag = target.tagName.toLowerCase();
  return tag === "input" || tag === "textarea" || tag === "select" || target.isContentEditable;
}

// The keyboard router. Priority is fixed and explicit:
//
//	open modal/drawer  → owns every key (MUI focus trap)
//	editable field     → owns every key (typing must never be stolen)
//	canvas             → app shortcuts
//
// Stage 12 replaces the switch with the Vim mode machine; this order stays.
export function useAppKeyboard({ onEscape, onArrange, onFit }: AppShortcuts): void {
  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      if (event.defaultPrevented) return;
      if (document.querySelector(".MuiModal-root")) return;
      if (isEditableTarget(event.target)) return;
      switch (event.key) {
        case "Escape":
          onEscape();
          break;
        case "a":
        case "A":
          event.preventDefault();
          onArrange();
          break;
        case "f":
        case "F":
          event.preventDefault();
          onFit();
          break;
        default:
          return;
      }
    };
    window.addEventListener("keydown", handler);
    return () => window.removeEventListener("keydown", handler);
  }, [onEscape, onArrange, onFit]);
}
