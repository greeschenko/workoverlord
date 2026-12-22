import type { Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  expectTitle,
  graph,
  openApp,
  runPrefix,
  selectBySearch,
} from "./helpers";

const P = runPrefix("Wiki");

async function noteBody(
  api: Parameters<typeof createNote>[0],
  id: string,
): Promise<string> {
  const res = await api.get(`/api/v1/notes/${id}`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as Note).body ?? "";
}

test.describe("wiki links", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("saving a body creates missing targets, renders clickable links/backlinks and rewrites on rename", async ({
    page,
    api,
  }) => {
    const targetTitle = `${P} Target`;
    const aliasTargetTitle = `${P} Alias Target`;
    const codeTitle = `${P} Code`;
    const source = await createNote(api, {
      title: `${P} Source`,
      type: "info",
      privacy: "local-ai",
      body: `See [[${targetTitle}]] and [[${aliasTargetTitle}|Alias]] and \`[[${codeTitle}]]\`.`,
    });

    await expect
      .poll(async () => (await graph(api)).notes.map((n) => n.title))
      .toEqual(expect.arrayContaining([targetTitle, aliasTargetTitle]));
    const snap = await graph(api);
    const target = snap.notes.find((n) => n.title === targetTitle)!;
    const aliasTarget = snap.notes.find((n) => n.title === aliasTargetTitle)!;
    expect(target.type).toBe("info");
    expect(target.privacy).toBe("local-ai");
    expect(snap.notes.some((n) => n.title === codeTitle)).toBe(false);
    const sourceLinks = snap.wiki_links.filter((l) => l.from_id === source.id);
    expect(sourceLinks.map((l) => `${l.target}:${l.label}:${l.status}`)).toEqual([
      `${aliasTargetTitle}:Alias:resolved`,
      `${targetTitle}:${targetTitle}:resolved`,
    ]);

    await openApp(page);
    await selectBySearch(page, source.title);
    const detail = page.getByTestId("detail-children");
    const resolvedLink = detail.locator("a.wiki-link").filter({ hasText: targetTitle });
    await expect(resolvedLink).toHaveAttribute("data-wiki-status", "resolved");
    await expect(detail.locator("a.wiki-link").filter({ hasText: "Alias" })).toBeVisible();
    await expect(detail.locator("a.wiki-link").filter({ hasText: codeTitle })).toHaveCount(0);
    await expect(detail).toContainText(`[[${codeTitle}]]`);

    // Click in detail Body selects, centres and opens the linked note; its
    // LINKS section exposes the incoming backlink. Zoom out enough that the
    // wide Body wing sits inside the map viewport before clicking.
    await page.keyboard.press("-");
    await page.keyboard.press("-");
    await resolvedLink.click();
    await expectTitle(page, targetTitle);
    const targetDetail = page.getByTestId("detail-children");
    const backlink = targetDetail
      .locator('[data-testid="detail-wiki-link"][data-wiki-direction="in"]');
    await expect(backlink).toHaveCount(1);
    await expect(targetDetail).toContainText(source.title);
    await backlink.click();
    await expectTitle(page, source.title);

    // Preview dialog links are clickable too and close the dialog on navigate.
    await page.keyboard.press("p");
    const preview = page.getByTestId("preview-body");
    await expect(preview).toBeVisible();
    await preview.locator("a.wiki-link").filter({ hasText: "Alias" }).click();
    await expectTitle(page, aliasTargetTitle);
    await expect(preview).toHaveCount(0);

    // Renaming the target rewrites the source body and preserves the alias.
    const renamedTitle = `${P} Renamed Target`;
    const patch = await api.patch(`/api/v1/notes/${aliasTarget.id}`, {
      data: { title: renamedTitle },
    });
    expect(patch.status()).toBe(200);
    await expect
      .poll(() => noteBody(api, source.id))
      .toContain(`[[${renamedTitle}|Alias]]`);
    await selectBySearch(page, source.title);
    await expect(
      page.getByTestId("detail-children").locator("a.wiki-link").filter({ hasText: "Alias" }),
    ).toHaveAttribute("data-wiki-target", renamedTitle);
  });

  test("ambiguous targets open a picker and a deleted target is recreated on next body save", async ({
    page,
    api,
  }) => {
    const dupTitle = `${P} Duplicate`;
    const first = await createNote(api, { title: dupTitle });
    const second = await createNote(api, { title: dupTitle });
    const source = await createNote(api, {
      title: `${P} Ambiguous Source`,
      body: `Pick [[${dupTitle}]] and [[${P} Gone]].`,
    });
    const gone = (await graph(api)).notes.find((n) => n.title === `${P} Gone`)!;
    expect(gone).toBeTruthy();
    expect((await graph(api)).notes.filter((n) => n.title === dupTitle)).toHaveLength(2);

    // Delete the auto-created target and trigger a body save: missing target
    // is created fresh rather than reviving the trashed row.
    expect((await api.delete(`/api/v1/notes/${gone.id}`)).status()).toBe(204);
    const patched = await api.patch(`/api/v1/notes/${source.id}`, {
      data: { body: `Pick [[${dupTitle}]] and [[${P} Gone]] again.` },
    });
    expect(patched.status()).toBe(200);
    const afterDelete = await graph(api);
    const recreated = afterDelete.notes.find((n) => n.title === `${P} Gone`);
    expect(recreated).toBeTruthy();
    expect(recreated!.id).not.toBe(gone.id);

    await openApp(page);
    await selectBySearch(page, source.title);
    const detail = page.getByTestId("detail-children");
    const ambiguousLink = detail.locator("a.wiki-link").filter({ hasText: dupTitle });
    await expect(ambiguousLink).toHaveAttribute("data-wiki-status", "ambiguous");
    await expect(detail.locator("a.wiki-link").filter({ hasText: `${P} Gone` })).toHaveAttribute(
      "data-wiki-status",
      "resolved",
    );

    await page.keyboard.press("-");
    await page.keyboard.press("-");
    await ambiguousLink.click();
    const picker = page.getByTestId("wiki-picker-dialog");
    await expect(picker).toBeVisible();
    await expect(picker.getByTestId("picker-item")).toHaveCount(2);
    await picker
      .getByTestId("picker-item")
      .filter({ hasText: dupTitle })
      .first()
      .click();
    await expect(picker).toHaveCount(0);
    await expect(page.getByTestId("status-title")).toHaveText(dupTitle);
    expect([first.id, second.id]).toContain(
      (await graph(api)).notes.find((n) => n.title === dupTitle)!.id,
    );
  });

  test("body editor offers Insert link and [[ autocomplete", async ({ page, api }) => {
    const targetTitle = `${P} Editor Target`;
    const secondTitle = `${P} Editor Second`;
    await createNote(api, { title: targetTitle });
    await createNote(api, { title: secondTitle });
    const source = await createNote(api, { title: `${P} Editor Source`, body: "start" });
    await openApp(page);
    await selectBySearch(page, source.title);
    await page.keyboard.press("e");
    const editor = page.locator(".cm-content");
    await expect(editor).toBeVisible();

    // Insert-link picker inserts at the cursor.
    await page.getByTestId("insert-wiki-link").click();
    const picker = page.getByTestId("wiki-picker-dialog");
    await expect(picker).toBeVisible();
    await picker.getByTestId("picker-input").fill(targetTitle);
    await picker.getByTestId("picker-item").filter({ hasText: targetTitle }).click();
    await expect(picker).toHaveCount(0);
    await expect(editor).toContainText(`[[${targetTitle}]]`);

    // Typing [[ opens the completion list with matching notes.
    await editor.click();
    await page.keyboard.press("Control+End");
    await page.keyboard.type(" [[Editor S");
    await expect(page.locator(".cm-tooltip-autocomplete")).toBeVisible();
    await expect(
      page.locator(".cm-tooltip-autocomplete").getByText(secondTitle, { exact: true }),
    ).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(editor).toContainText(`[[${secondTitle}]]`);

    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.locator(".cm-content")).toHaveCount(0);
    await expect
      .poll(async () => {
        const body = await noteBody(api, source.id);
        return body.includes(`[[${targetTitle}]]`) && body.includes(`[[${secondTitle}]]`);
      })
      .toBe(true);
    const detail = page.getByTestId("detail-children");
    await expect(detail.locator("a.wiki-link").filter({ hasText: secondTitle })).toHaveAttribute(
      "data-wiki-status",
      "resolved",
    );
  });
});
