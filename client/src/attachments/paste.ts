// Clipboard helpers for the mind map. Pasted blobs are unnamed (or named
// "image.png" by the browser), so the client gives them deterministic, safe
// basenames — the server validates filenames and must never see a path.

const EXTENSIONS: Record<string, string> = {
  "image/png": "png",
  "image/jpeg": "jpg",
  "image/webp": "webp",
  "image/gif": "gif",
  "image/svg+xml": "svg",
  "video/mp4": "mp4",
  "audio/mpeg": "mp3",
  "application/pdf": "pdf",
  "text/plain": "txt",
  "text/markdown": "md",
};

// pastedFilename builds a safe, timestamped basename: pasted-YYYYMMDD-HHMMSS.ext.
// The timestamp is UTC so the result is deterministic for tests; uniqueness is
// only cosmetic — attachment ids are independent.
export function pastedFilename(mime: string, at: Date): string {
  const type = (mime || "").toLowerCase();
  let ext = EXTENSIONS[type];
  if (!ext) {
    const subtype = type.split("/")[1] ?? "";
    ext = subtype.replace(/[^a-z0-9]/gi, "").slice(0, 8);
  }
  if (!ext) ext = "bin";
  const stamp = at
    .toISOString()
    .replace(/[-:]/g, "")
    .replace("T", "-")
    .slice(0, 15);
  return `pasted-${stamp}.${ext}`;
}

// filesFromClipboard extracts file items from a paste event. Copied files keep
// their own name; screenshots and unnamed blobs get a generated one.
export function filesFromClipboard(data: DataTransfer | null): File[] {
  if (!data) return [];
  const out: File[] = [];
  for (const item of data.items) {
    if (item.kind !== "file") continue;
    const file = item.getAsFile();
    if (!file) continue;
    const unnamed = !file.name || file.name === "image.png";
    out.push(
      unnamed ? new File([file], pastedFilename(file.type, new Date()), { type: file.type }) : file,
    );
  }
  return out;
}
