import path from "node:path";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";
import {
  addRelation,
  clickWorld,
  createNote,
  openApp,
  selectBySearch,
  setPositions,
  uploadFile,
} from "../e2e/helpers";

const here = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.resolve(here, "../../docs/screenshots");
const releaseFlow = readFileSync(path.join(here, "assets/release-flow.png"));

const POS = {
  root: { x: 0, y: 0 },
  plan: { x: 0, y: -220 },
  docs: { x: -420, y: -80 },
  compile: { x: -420, y: 150 },
  publish: { x: -140, y: 300 },
  verify: { x: 150, y: 300 },
  announce: { x: 420, y: 150 },
  idea: { x: 420, y: -80 },
  file: { x: -420, y: -300 },
};

async function paint(page: Page): Promise<void> {
  await page.evaluate(
    () => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))),
  );
}

async function shot(page: Page, name: string): Promise<void> {
  await page.mouse.move(8, 8); // leave canvas hover state
  await paint(page);
  await page.screenshot({ path: path.join(outDir, name), animations: "disabled", caret: "hide" });
}

test("capture README screenshots", async ({ page, request }) => {
  const root = await createNote(request, {
    title: "Ship WorkOverlord 1.0",
    type: "goal",
    tags: ["product", "release"],
    body: "Local-first knowledge + tasks.\nOne binary, open in a browser.",
  });
  const plan = await createNote(request, {
    title: "Release checklist",
    type: "plan",
    tags: ["release"],
    body: "Tag, build, verify, announce.",
  });
  const docs = await createNote(request, {
    title: "Write README & screenshots",
    type: "task",
    tags: ["docs", "release"],
    body: "## README\n\nRelease notes and demo screenshots.\n\n- install & release notes\n- deterministic demo data\n- animated tour",
  });
  const compile = await createNote(request, {
    title: "Cross-compile six targets",
    type: "task",
    tags: ["release"],
    body: "linux · darwin · windows\namd64 · arm64",
  });
  const publish = await createNote(request, {
    title: "Publish v1.0 release",
    type: "task",
    tags: ["release"],
    body: "Tag v1.0.0, watch CI,\nverify assets, publish.",
  });
  const verify = await createNote(request, {
    title: "Verify release assets",
    type: "task",
    tags: ["release"],
    body: "Checksums, install, run,\nsecond-instance check.",
  });
  const announce = await createNote(request, {
    title: "Draft announcement",
    type: "info",
    tags: ["docs"],
    body: "## Announcement\n- blog post\n- social teaser",
  });
  const idea = await createNote(request, {
    title: "Idea: graph search",
    type: "info",
    tags: ["product", "agent"],
    privacy: "local-ai",
    body: "Search titles, tags and files.\nThen ask the agent for next steps.",
  });
  const file = await uploadFile(request, docs.id, {
    name: "release-flow.png",
    mime: "image/png",
    buffer: releaseFlow,
  });

  await addRelation(request, plan.id, root.id, "part_of");
  for (const child of [docs, compile, publish, verify, announce]) {
    await addRelation(request, child.id, plan.id, "part_of");
  }
  await addRelation(request, publish.id, compile.id, "depends_on");
  await addRelation(request, idea.id, root.id, "related_to");

  await setPositions(request, [
    { id: root.id, ...POS.root, pinned: true },
    { id: plan.id, ...POS.plan },
    { id: docs.id, ...POS.docs },
    { id: compile.id, ...POS.compile },
    { id: publish.id, ...POS.publish },
    { id: verify.id, ...POS.verify },
    { id: announce.id, ...POS.announce },
    { id: idea.id, ...POS.idea },
    { id: file.id, ...POS.file, kind: "attachment" },
  ]);

  await openApp(page);
  await page.evaluate(() => document.fonts.ready.then(() => undefined));

  // 1. Map overview with a task selected and its detail pseudo-children open.
  await clickWorld(page, POS.docs);
  await expect(page.getByTestId("status-title")).toHaveText(docs.title);
  await page.keyboard.press("Space");
  await expect(page.getByTestId("detail-children")).toBeVisible();
  await page.keyboard.press("f");
  await page.keyboard.press("-"); // fit only knows node centres; one step out keeps boxes on screen
  await page.keyboard.press("z"); // centre the selected node so its pseudo-children are in frame
  await page.keyboard.press("z");
  // The wide obstacle-aware Body wing sits beyond the left detail column.
  await page.keyboard.press("-");
  await page.keyboard.press("-");
  await expect(page.getByTestId("detail-children")).toContainText("ATTACHMENTS (1)");
  await shot(page, "overview.png");

  // 2. Scheduler projection.
  await page.keyboard.press("W");
  await expect(page.getByTestId("now-dialog")).toBeVisible();
  await expect(page.getByTestId("now-candidate").first()).toBeVisible();
  await shot(page, "now.png");
  await page.keyboard.press("Escape");
  await expect(page.locator(".MuiModal-root")).toHaveCount(0);
  await page.getByTestId("status-mode").click();

  await page.keyboard.press("Escape");
  await expect(page.locator(".MuiModal-root")).toHaveCount(0);
  await page.getByTestId("status-mode").click();

  // 3. Search overlay with the docs-tagged notes.
  await page.keyboard.press("Escape");
  await page.keyboard.press("/");
  await page.getByTestId("picker-input").fill("docs");
  await expect(page.getByTestId("picker-item").first()).toBeVisible();
  await shot(page, "search.png");
  await page.keyboard.press("Escape");

  // 4. Command palette with creation commands and shortcuts.
  await page.keyboard.press(":");
  await page.getByTestId("picker-input").fill("new");
  await expect(page.getByTestId("picker-item").filter({ hasText: "New sibling note" })).toBeVisible();
  await shot(page, "palette.png");
  await page.keyboard.press("Escape");

  // 5. Properties dialog for a task.
  await selectBySearch(page, publish.title);
  await page.keyboard.press("P");
  await expect(page.getByTestId("picker-item").filter({ hasText: "privacy · local-ai" })).toBeVisible();
  await shot(page, "properties.png");
  await page.keyboard.press("Escape");
  await expect(page.locator(".MuiModal-root")).toHaveCount(0);
  await page.getByTestId("status-mode").click(); // release dialog focus before Vim keys

  // 6. Markdown body editor with vim status.
  await selectBySearch(page, docs.title);
  await page.keyboard.press("e");
  await expect(page.locator(".cm-content")).toBeVisible();
  await expect(page.locator(".cm-content")).toContainText("deterministic demo data");
  await shot(page, "editor.png");
});
