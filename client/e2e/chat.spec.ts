import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  openApp,
  runPrefix,
  selectBySearch,
} from "./helpers";

const P = runPrefix("ChatCtx");

test.describe("embedded OpenCode chat", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("shows a clear disabled state when OpenCode is not available", async ({ page }) => {
    await openApp(page);
    await page.getByTestId("chat").click();
    await expect(page.getByTestId("chat-panel")).toBeVisible();
    await expect(page.getByTestId("chat-unavailable")).toContainText(/not found|not available/i);
    await page.getByTestId("chat-close").click();
    await expect(page.getByTestId("chat-panel")).toHaveCount(0);
  });

  test("Ctrl+click and context chips send one map point, selected notes and ids", async ({ page, api }) => {
    const note1 = await createNote(api, { title: `${P} first` });
    const note2 = await createNote(api, { title: `${P} second` });
    const bootstrap = {
      status: { available: true, workspace: "/tmp/wo-e2e-chat", session_id: "ses_1" },
      session: { id: "ses_1", title: "WorkOverlord chat", agent: "workoverlord" },
      models: [{ id: "m1", provider_id: "p1", model_id: "m1", name: "Model One" }],
      model: { id: "m1", provider_id: "p1" },
      messages: [],
    };
    let sent: { context?: unknown } | null = null;
    await page.route("**/api/v1/chat/bootstrap", (route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(bootstrap) }),
    );
    await page.route("**/api/v1/chat/messages", async (route) => {
      sent = route.request().postDataJSON();
      await route.fulfill({
        status: 200,
        contentType: "text/event-stream",
        body: 'event: delta\ndata: {"type":"delta","text":"ok"}\n\nevent: done\ndata: {"type":"done"}\n\n',
      });
    });

    await openApp(page);
    await selectBySearch(page, note1.title);
    const box = (await page.getByTestId("map").boundingBox())!;
    await page.keyboard.down("Control");
    await page.mouse.click(box.x + box.width * 0.5, box.y + box.height * 0.5);
    await page.keyboard.up("Control");
    await expect(page.getByTestId("chat-panel")).toBeVisible();
    await expect(page.getByTestId("chat-context-point")).toContainText("Map point");

    // A second Ctrl+click replaces the single point.
    await page.keyboard.down("Control");
    await page.mouse.click(box.x + box.width * 0.6, box.y + box.height * 0.4);
    await page.keyboard.up("Control");
    await expect(page.getByTestId("chat-context-point")).toHaveCount(1);

    await page.getByTestId("chat-attach-selection").click();
    await expect(page.getByTestId("chat-context-note")).toContainText(note1.title);

    await page.getByTestId("chat-add-ids").click();
    await page.getByTestId("chat-ids-input").fill(`${note2.id}, raw-extra-id`);
    await page.getByTestId("chat-ids-add").click();
    await expect(page.getByTestId("chat-context-note")).toHaveCount(3);

    await page.getByTestId("chat-input").fill("what is here?");
    await page.getByTestId("chat-send").click();
    await expect(page.getByTestId("chat-message-assistant").last()).toContainText("ok");
    expect(sent).not.toBeNull();
    const context = sent!.context as { map_point: { x: number; y: number }; note_ids: string[] };
    expect(typeof context.map_point.x).toBe("number");
    expect(typeof context.map_point.y).toBe("number");
    expect(context.note_ids).toEqual(expect.arrayContaining([note1.id, note2.id, "raw-extra-id"]));
    await expect(page.getByTestId("chat-context-point")).toHaveCount(0);
    await expect(page.getByTestId("chat-context-note")).toHaveCount(0);
  });

  test("loads history, selects a model and streams a reply with tool cards", async ({ page }) => {
    const bootstrap = {
      status: { available: true, workspace: "/tmp/wo-e2e-chat", session_id: "ses_1" },
      session: { id: "ses_1", title: "WorkOverlord chat", agent: "workoverlord" },
      models: [
        { id: "m1", provider_id: "p1", model_id: "m1", name: "Model One", variants: ["high"] },
        { id: "m2", provider_id: "p2", model_id: "m2", name: "Model Two" },
      ],
      model: { id: "m1", provider_id: "p1" },
      messages: [
        { id: "h1", role: "user", text: "old question" },
        { id: "h2", role: "assistant", text: "history reply" },
      ],
    };
    let modelChange: unknown = null;
    const stream = [
      'event: delta\ndata: {"type":"delta","text":"Hello "}\n\n',
      'event: delta\ndata: {"type":"delta","text":"map"}\n\n',
      'event: tool\ndata: {"type":"tool","tool":{"id":"t1","name":"workoverlord_search_notes","status":"done"}}\n\n',
      'event: done\ndata: {"type":"done"}\n\n',
    ].join("");
    await page.route("**/api/v1/chat/bootstrap", (route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(bootstrap) }),
    );
    await page.route("**/api/v1/chat/model", async (route) => {
      modelChange = route.request().postDataJSON();
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ model: modelChange }),
      });
    });
    await page.route("**/api/v1/chat/messages", (route) =>
      route.fulfill({ status: 200, contentType: "text/event-stream", body: stream }),
    );

    await openApp(page);
    await page.getByTestId("chat").click();
    await expect(page.getByTestId("chat-panel")).toBeVisible();
    await expect(page.getByTestId("chat-messages")).toContainText("history reply");

    const modelSelect = page.getByRole("combobox", { name: "Model" });
    await modelSelect.click();
    await page.getByRole("option", { name: /Model Two/ }).click();
    await expect.poll(() => modelChange).toMatchObject({ id: "m2", provider_id: "p2" });

    await page.getByTestId("chat-input").fill("what is on my map?");
    await page.getByTestId("chat-send").click();
    await expect(page.getByTestId("chat-message-user").last()).toContainText("what is on my map?");
    await expect(page.getByTestId("chat-message-assistant").last()).toContainText("Hello map");
    await expect(page.getByTestId("chat-message-assistant").last()).toContainText(
      "workoverlord_search_notes",
    );
  });
});
