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
});
