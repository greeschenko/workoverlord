import { describe, expect, test } from "vitest";
import { pastedFilename } from "./paste";

describe("pastedFilename", () => {
  const at = new Date("2026-11-26T09:15:00.000Z");

  test("uses a safe, timestamped basename and a known extension", () => {
    expect(pastedFilename("image/png", at)).toBe("pasted-20261126-091500.png");
    expect(pastedFilename("image/jpeg", at)).toBe("pasted-20261126-091500.jpg");
    expect(pastedFilename("video/mp4", at)).toBe("pasted-20261126-091500.mp4");
  });

  test("falls back to the MIME subtype, then to bin", () => {
    expect(pastedFilename("image/heic", at)).toBe("pasted-20261126-091500.heic");
    expect(pastedFilename("", at)).toBe("pasted-20261126-091500.bin");
    expect(pastedFilename("weird/thing+xml", at)).toBe("pasted-20261126-091500.thingxml");
  });

  test("is always a safe basename (no separators, no leading dot)", () => {
    for (const mime of ["image/png", "", "application/../evil", "a/b/c"]) {
      const name = pastedFilename(mime, at);
      expect(name.startsWith("pasted-")).toBe(true);
      expect(name).not.toContain("/");
      expect(name).not.toContain("\\");
    }
  });
});
