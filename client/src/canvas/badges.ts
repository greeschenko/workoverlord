// Privacy badge palette used by the canvas renderer. Keeping the mapping pure
// makes the visual rule testable without a canvas.

export interface PrivacyBadge {
  /** Lock stroke/fill colour. */
  color: string;
  /** Human label for help/legend text. */
  label: string;
}

export function privacyBadge(privacy: string): PrivacyBadge | null {
  switch (privacy) {
    case "local-ai":
      return { color: "#e0af68", label: "local AI only" };
    case "cloud-forbidden":
      return { color: "#f7768e", label: "never leaves this device" };
    default:
      return null;
  }
}
