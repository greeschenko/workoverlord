import type { Attachment, Note } from "../src/api/types";
import { expect, test } from "./fixtures";
import {
  camera,
  cleanupPrefix,
  createNote,
  expectTitle,
  graph,
  openApp,
  openPanel,
  pick,
  PNG_1PX,
  runPrefix,
  selectBySearch,
  setPositions,
  textFile,
  uploadFile,
  videoFile,
  worldPoint,
} from "./helpers";

const P = runPrefix("Files");
let owner: Note;
let other: Note;
let png: Attachment;
let txt: Attachment;
let vid: Attachment;
let doomed: Attachment;
let doomedNote: Note;

const POS = {
  owner: { x: 0, y: 0 },
  other: { x: 0, y: 300 },
};

async function listAttachments(api: Parameters<typeof createNote>[0], noteID: string) {
  const res = await api.get(`/api/v1/notes/${noteID}/attachments`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as { attachments: Attachment[] }).attachments;
}

function row(page: import("@playwright/test").Page, filename: string) {
  return page
    .locator('[data-testid="detail-children"] [data-detail-kind="attachment"]')
    .filter({ hasText: filename });
}

test.describe("attachments: upload, preview, link, focus, drop", () => {
  test.beforeAll(async ({ api }) => {
    owner = await createNote(api, { title: `${P} owner` });
    other = await createNote(api, { title: `${P} other` });
    png = await uploadFile(api, owner.id, { name: `${P}-pixel.png`, mime: "image/png", buffer: PNG_1PX });
    txt = await uploadFile(api, other.id, textFile(`${P}-notes.txt`));
    vid = await uploadFile(api, other.id, videoFile(`${P}-clip.mp4`));
    doomedNote = await createNote(api, { title: `${P} doomed` });
    doomed = await uploadFile(api, doomedNote.id, textFile(`${P}-delete-me.txt`, "delete me"));
  });

  test.beforeEach(async ({ api }) => {
    await setPositions(api, [
      { id: owner.id, ...POS.owner },
      { id: other.id, ...POS.other },
    ]);
  });

  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("an attachment can be deleted with undo", async ({ page, api }) => {
    const pos = { x: 260, y: -120 };
    await setPositions(api, [{ kind: "attachment", id: doomed.id, ...pos }]);
    await openApp(page);
    const screen = await worldPoint(page, pos);
    await page.mouse.click(screen.x, screen.y);
    await openPanel(page);
    await expect(page.getByTestId("delete-attachment")).toBeVisible();
    await page.getByTestId("delete-attachment").click();
    await expect(page.getByTestId("confirm-dialog")).toBeVisible();
    await page.getByTestId("confirm-action").click();
    await expect(page.getByTestId("confirm-dialog")).toHaveCount(0);
    await expect
      .poll(async () => (await graph(api)).attachments.some((a) => a.id === doomed.id))
      .toBe(false);

    await page.keyboard.press("u");
    await expect
      .poll(async () => (await graph(api)).attachments.some((a) => a.id === doomed.id))
      .toBe(true);
    const content = await api.get(`/api/v1/attachments/${doomed.id}/content`);
    expect(content.status()).toBe(200);
  });

  test("detail children list an image attachment with its thumbnail", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, owner.title);
    await expect(page.getByTestId("detail-children")).toContainText("ATTACHMENTS (1)");
    await expect(page.getByTestId("detail-children").locator(`img[alt="${png.filename}"]`)).toBeVisible();

    const snap = await graph(api);
    const stored = snap.attachments.find((a) => a.id === png.id);
    expect(stored?.note_id).toBe(owner.id);
    expect(stored?.checksum).toBe(png.checksum);
  });

  test("Attach file uploads through the hidden input", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, owner.title);
    await page
      .locator('input[type="file"]')
      .setInputFiles({ name: `${P}-ui-upload.png`, mimeType: "image/png", buffer: PNG_1PX });

    await expect
      .poll(async () => (await listAttachments(api, owner.id)).length)
      .toBe(2);
    // Adding an attachment keeps the current note selected and focused.
    await expect(page.getByTestId("status-title")).toHaveText(owner.title);
    await expect(page.getByTestId("panel-title")).toHaveText(owner.title);
    await expect(page.getByTestId("detail-children")).toContainText("ATTACHMENTS (2)");
    await expect(page.getByTestId("detail-children")).toContainText(`${P}-ui-upload.png`);
  });

  test("identical bytes dedupe to one content-addressed blob", async ({ api }) => {
    const first = await uploadFile(api, owner.id, {
      name: `${P}-dedupe-a.png`,
      mime: "image/png",
      buffer: PNG_1PX,
    });
    const second = await uploadFile(api, owner.id, {
      name: `${P}-dedupe-b.png`,
      mime: "image/png",
      buffer: PNG_1PX,
    });

    expect(first.id).not.toBe(second.id);
    expect(first.checksum).toBe(second.checksum);
    expect(first.storage_key).toBe(second.storage_key);

    const a = await api.get(`/api/v1/attachments/${first.id}/content`);
    const b = await api.get(`/api/v1/attachments/${second.id}/content`);
    expect(a.status()).toBe(200);
    expect(b.status()).toBe(200);
    expect(Buffer.from(await a.body()).equals(Buffer.from(await b.body()))).toBe(true);
  });

  test("image preview opens a lightbox with zoom and reset", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, owner.title);
    await row(page, png.filename).getByRole("button", { name: "preview" }).click();

    const image = page.locator(`.MuiDialog-root img[alt="${png.filename}"]`);
    await expect(image).toBeVisible();
    await page.getByRole("button", { name: "zoom in" }).click();
    await expect.poll(async () => (await image.getAttribute("style")) ?? "").toContain("scale(1.25)");
    await page.getByRole("button", { name: "reset zoom" }).click();
    await expect.poll(async () => (await image.getAttribute("style")) ?? "").toContain("scale(1)");
    await page.getByRole("button", { name: "close preview" }).click();
    await expect(image).toHaveCount(0);
  });

  test("video and generic files get the right preview", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, other.title);

    await row(page, vid.filename).getByRole("button", { name: "preview" }).click();
    await expect(page.locator(".MuiDialog-root video")).toBeVisible();
    await page.getByRole("button", { name: "close preview" }).click();

    await row(page, txt.filename).getByRole("button", { name: "preview" }).click();
    await expect(page.locator(".MuiDialog-root")).toContainText("text/plain");
    await expect(page.getByRole("link", { name: "Open file" })).toHaveAttribute(
      "href",
      `/api/v1/attachments/${txt.id}/content`,
    );
    await page.getByRole("button", { name: "close preview" }).click();
  });

  test("PDF and audio files get inline previews", async ({ page, api }) => {
    // A dedicated note keeps these media attachments from changing the
    // fallback placement used by the other attachment tests.
    const media = await createNote(api, { title: `${P} media` });
    const pdf = await uploadFile(api, media.id, {
      name: `${P}-paper.pdf`,
      mime: "application/pdf",
      buffer: Buffer.from("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n"),
    });
    const audio = await uploadFile(api, media.id, {
      name: `${P}-sound.mp3`,
      mime: "audio/mpeg",
      buffer: Buffer.from("ID3acceptance-audio"),
    });
    await openApp(page);
    await selectBySearch(page, media.title);

    await row(page, audio.filename).getByRole("button", { name: "preview" }).click();
    const player = page.locator(".MuiDialog-root audio");
    await expect(player).toBeVisible();
    await expect(player).toHaveAttribute("controls", "");
    await expect(player).toHaveAttribute("src", `/api/v1/attachments/${audio.id}/content`);
    await page.keyboard.press("Escape");
    await expect(page.locator(".MuiDialog-root")).toHaveCount(0);

    await row(page, pdf.filename).getByRole("button", { name: "preview" }).click();
    const frame = page.getByTestId("pdf-preview");
    await expect(frame).toBeVisible();
    await expect(frame).toHaveAttribute("src", new RegExp(`/api/v1/attachments/${pdf.id}/content`));
    await page.getByRole("button", { name: "close preview" }).click();
    await expect(frame).toHaveCount(0);

    // A focused file node exposes the same preview action in detail-children.
    await selectBySearch(page, pdf.filename);
    await expect(page.getByTestId("preview-attachment")).toBeVisible();
    await page.getByTestId("preview-attachment").click();
    await expect(page.getByTestId("pdf-preview")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("pdf-preview")).toHaveCount(0);
  });

  test("focus on a file moves the camera but keeps the note selected", async ({ page }) => {
    await openApp(page);
    await selectBySearch(page, owner.title);
    const before = await camera(page);

    await row(page, png.filename).getByRole("button", { name: "focus" }).click();
    await expect.poll(async () => (await camera(page)).x).not.toBeCloseTo(before.x, 0);
    await expectTitle(page, owner.title);
    await expect(page.getByTestId("panel-title")).toHaveText(owner.title);
  });

  test("Link existing reuses a file and unlink removes the edge", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, other.title);
    await page.getByRole("button", { name: "Link existing" }).click();
    await pick(page, png.filename);

    await expect
      .poll(async () => {
        const snap = await graph(api);
        return snap.attachment_links.some(
          (l) => l.attachment_id === png.id && l.note_id === other.id,
        );
      })
      .toBe(true);
    await expect(page.getByTestId("detail-children")).toContainText("linked");

    await row(page, png.filename).getByRole("button", { name: "unlink" }).click();
    await expect
      .poll(async () => {
        const snap = await graph(api);
        return snap.attachment_links.some(
          (l) => l.attachment_id === png.id && l.note_id === other.id,
        );
      })
      .toBe(false);
  });

  test("dropping a file on a note uploads it to that note", async ({ page, api }) => {
    await openApp(page);
    await selectBySearch(page, owner.title);
    const point = await worldPoint(page, POS.owner);
    const name = `${P}-dropped.txt`;

    await page.getByTestId("map-drop").evaluate(
      (el, args) => {
        const dt = new DataTransfer();
        dt.items.add(new File([args.body], args.name, { type: "text/plain" }));
        el.dispatchEvent(
          new DragEvent("drop", {
            bubbles: true,
            cancelable: true,
            clientX: args.x,
            clientY: args.y,
            dataTransfer: dt,
          }),
        );
      },
      { x: point.x, y: point.y, name, body: "dropped by playwright" },
    );

    await expect
      .poll(async () => (await listAttachments(api, owner.id)).some((a) => a.filename === name))
      .toBe(true);
    await expectTitle(page, owner.title);
    await expect(page.getByTestId("panel-title")).toHaveText(owner.title);
    await expect(page.getByTestId("detail-children")).toContainText(name);
  });
});
