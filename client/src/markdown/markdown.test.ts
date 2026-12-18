import { describe, expect, test } from "vitest";
import { parseMarkdown, renderMarkdownHtml, renderMarkdownText } from "./markdown";

describe("parseMarkdown", () => {
  test("headings, paragraphs and lists", () => {
    const blocks = parseMarkdown("# Title\nSome text\n- one\n- two\n1. first");
    expect(blocks.map((b) => b.type)).toEqual(["heading", "paragraph", "list", "list", "list"]);
    expect(blocks[0]).toMatchObject({ type: "heading", level: 1 });
  });

  test("inline bold, italic and code", () => {
    const blocks = parseMarkdown("A **bold** and *italic* with `code`.");
    const runs = blocks[0].type === "paragraph" ? blocks[0].runs : [];
    expect(runs.find((r) => r.bold)?.text).toBe("bold");
    expect(runs.find((r) => r.italic)?.text).toBe("italic");
    expect(runs.find((r) => r.code)?.text).toBe("code");
  });

  test("fenced code keeps its lines verbatim", () => {
    const blocks = parseMarkdown("```go\nfmt.Println(\"x\")\n```");
    expect(blocks).toHaveLength(1);
    expect(blocks[0]).toMatchObject({ type: "code", text: "fmt.Println(\"x\")" });
  });

  test("blockquotes and links", () => {
    const blocks = parseMarkdown("> quoted\n[site](https://example.com)");
    expect(blocks[0].type).toBe("quote");
    const runs = blocks[1].type === "paragraph" ? blocks[1].runs : [];
    expect(runs.find((r) => r.link)?.text).toBe("site");
  });

  test("records blank lines between blocks, not inside fenced code", () => {
    expect(parseMarkdown("a\nb").map((b) => b.blankBefore ?? 0)).toEqual([0, 0]);
    expect(parseMarkdown("a\n\nb").map((b) => b.blankBefore ?? 0)).toEqual([0, 1]);
    expect(parseMarkdown("a\n\n\nb").map((b) => b.blankBefore ?? 0)).toEqual([0, 2]);

    const blocks = parseMarkdown("a\n\n```\nx\n\ny\n```\n\nb");
    expect(blocks.map((b) => b.type)).toEqual(["paragraph", "code", "paragraph"]);
    expect(blocks[1].type === "code" ? blocks[1].text : "").toBe("x\n\ny");
    expect(blocks[1].blankBefore).toBe(1);
    expect(blocks[2].blankBefore).toBe(1);
  });
});

describe("renderMarkdownHtml", () => {
  test("renders the supported subset and escapes HTML", () => {
    const html = renderMarkdownHtml("# Hi\nA **b** <script>alert(1)</script>\n- x");
    expect(html).toContain("<h1>Hi</h1>");
    expect(html).toContain("<strong>b</strong>");
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
    expect(html).toContain("<li>x</li>");
  });

  test("rejects javascript: links", () => {
    const html = renderMarkdownHtml("[x](javascript:alert(1))");
    expect(html).not.toContain("javascript:");
  });
});

describe("renderMarkdownText", () => {
  test("strips markdown syntax and keeps readable plain text", () => {
    const source = [
      "# Heading",
      "",
      "Some **bold** and *italic* with `code` and [site](https://example.com).",
      "",
      "- first item",
      "- second item",
      "",
      "1. one",
      "2. two",
      "",
      "> quoted text",
      "",
      "```go",
      "fmt.Println(\"hi\")",
      "```",
    ].join("\n");
    expect(renderMarkdownText(source)).toBe(
      [
        "Heading",
        "Some bold and italic with code and site.",
        "- first item\n- second item",
        "1. one\n2. two",
        "quoted text",
        "fmt.Println(\"hi\")",
      ].join("\n\n"),
    );
  });

  test("empty or whitespace-only bodies produce empty text", () => {
    expect(renderMarkdownText("")).toBe("");
    expect(renderMarkdownText("  \n\n  ")).toBe("");
  });
});
