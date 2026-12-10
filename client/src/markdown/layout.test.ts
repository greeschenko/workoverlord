import { describe, expect, test } from "vitest";
import { layoutMarkdown } from "./layout";
import { parseMarkdown } from "./markdown";

// Deterministic fake measurement: 7px per character.
const measure = (text: string) => text.length * 7;

describe("layoutMarkdown", () => {
  test("caps the number of lines and reports truncation", () => {
    const body = Array.from({ length: 20 }, (_, i) => `line ${i}`).join("\n");
    const layout = layoutMarkdown(parseMarkdown(body), 500, measure, 10);
    expect(layout.lines.length).toBeLessThanOrEqual(10);
    expect(layout.truncated).toBe(true);
  });

  test("wraps a long paragraph", () => {
    const body = "word ".repeat(40);
    const layout = layoutMarkdown(parseMarkdown(body), 70, measure, 10);
    expect(layout.lines.length).toBeGreaterThan(1);
    for (const line of layout.lines) {
      const width = line.runs.reduce((sum, run) => sum + measure(run.text), 0);
      expect(width).toBeLessThanOrEqual(80);
    }
  });

  test("headings and list bullets keep their visual markers", () => {
    const layout = layoutMarkdown(parseMarkdown("# Head\n- item"), 300, measure, 10);
    expect(layout.lines[0].runs.map((r) => r.text).join("")).toBe("Head");
    const listLine = layout.lines[1].runs.map((r) => r.text).join("");
    expect(listLine.startsWith("• ")).toBe(true);
  });

  test("inline bold keeps its own font", () => {
    const layout = layoutMarkdown(parseMarkdown("plain **bold**"), 300, measure, 10);
    const fonts = layout.lines[0].runs.map((r) => r.font);
    expect(fonts.some((f) => f.includes("600"))).toBe(true);
  });

  test("blank lines become visible paragraph gaps, capped at two", () => {
    const one = layoutMarkdown(parseMarkdown("first\n\nsecond"), 300, measure, 10);
    expect(one.lines).toHaveLength(2);
    expect(one.lines[1].gapBefore).toBe(16);

    const two = layoutMarkdown(parseMarkdown("first\n\n\nsecond"), 300, measure, 10);
    expect(two.lines[1].gapBefore).toBe(32);

    const many = layoutMarkdown(parseMarkdown("first\n\n\n\n\nsecond"), 300, measure, 10);
    expect(many.lines[1].gapBefore).toBe(32);

    const none = layoutMarkdown(parseMarkdown("first\nsecond"), 300, measure, 10);
    expect(none.lines[1].gapBefore ?? 0).toBe(0);
  });

  test("gaps do not consume the ten text-line budget", () => {
    const body = Array.from({ length: 10 }, (_, i) => `line ${i}`).join("\n\n");
    const layout = layoutMarkdown(parseMarkdown(body), 500, measure, 10);
    expect(layout.lines).toHaveLength(10);
    expect(layout.lines.slice(1).every((line) => (line.gapBefore ?? 0) === 16)).toBe(true);
  });
});
