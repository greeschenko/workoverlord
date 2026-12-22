import { describe, expect, test } from "vitest";
import { filterWikiTitles, wikiCompletionContext } from "./completion";

describe("wiki completion helpers", () => {
  test("detects an open [[ target prefix before the cursor", () => {
    expect(wikiCompletionContext("See [[Tar", 9)).toEqual({ from: 6, query: "Tar", closedAfter: false });
    expect(wikiCompletionContext("[[My Note]] tail", 7)).toEqual({ from: 2, query: "My No", closedAfter: true });
    expect(wikiCompletionContext("[[Target|al", 11)).toBeNull();
    expect(wikiCompletionContext("no brackets Tar", 15)).toBeNull();
    expect(wikiCompletionContext("[[done]] later", 14)).toBeNull();
    expect(wikiCompletionContext("`[[code", 7)).toBeNull();
  });

  test("filters titles case-insensitively with prefix matches first", () => {
    const titles = ["Release notes", "Ship release", "Alpha", "release plan", "Beta"];
    expect(filterWikiTitles(titles, "rel")).toEqual(["Release notes", "release plan", "Ship release"]);
    expect(filterWikiTitles(titles, " rel ")).toEqual(["Release notes", "release plan", "Ship release"]);
    expect(filterWikiTitles(titles, "")).toEqual(["Alpha", "Beta", "Release notes", "release plan", "Ship release"]);
    expect(filterWikiTitles(titles, "zz")).toEqual([]);
  });
});
