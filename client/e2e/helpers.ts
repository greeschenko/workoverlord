import { expect, type APIRequestContext, type Page } from "@playwright/test";

export interface SeededGraph {
  root: string;
  child: string;
  leaf: string;
}

async function createNote(
  request: APIRequestContext,
  title: string,
  type = "info",
  body = "",
): Promise<string> {
  const res = await request.post("/api/v1/notes", { data: { type, title, body } });
  expect(res.ok()).toBeTruthy();
  const note = (await res.json()) as { id: string };
  return note.id;
}

export async function seedGraph(request: APIRequestContext, prefix: string): Promise<SeededGraph> {
  const root = await createNote(request, `${prefix} root`, "plan");
  const child = await createNote(request, `${prefix} child`, "task");
  const leaf = await createNote(
    request,
    `${prefix} leaf`,
    "info",
    "# Leaf heading\nSome **bold** text.\n- one\n- two",
  );
  await request.put("/api/v1/relations", {
    data: { from: child, to: root, kind: "part_of" },
  });
  await request.put("/api/v1/relations", {
    data: { from: leaf, to: child, kind: "part_of" },
  });
  return { root, child, leaf };
}

export async function selectBySearch(page: Page, title: string): Promise<void> {
  await page.keyboard.press("/");
  const input = page.getByPlaceholder(/search titles/i);
  await expect(input).toBeVisible();
  await input.fill(title);
  await page.keyboard.press("Enter");
  await expect(page.locator("body")).toContainText(title);
}

export async function openProperties(page: Page): Promise<void> {
  await page.keyboard.press("P");
  await expect(page.getByPlaceholder(/filter types/i)).toBeVisible();
}
