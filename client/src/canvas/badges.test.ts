import { describe, expect, test } from "vitest";
import { privacyBadge } from "./badges";

describe("privacyBadge", () => {
  test("public notes have no lock", () => {
    expect(privacyBadge("public")).toBeNull();
    expect(privacyBadge("unknown")).toBeNull();
  });

  test("local-ai and cloud-forbidden get distinct lock colours", () => {
    const local = privacyBadge("local-ai")!;
    const cloud = privacyBadge("cloud-forbidden")!;
    expect(local.color).toBe("#e0af68");
    expect(cloud.color).toBe("#f7768e");
    expect(local.color).not.toBe(cloud.color);
  });
});
