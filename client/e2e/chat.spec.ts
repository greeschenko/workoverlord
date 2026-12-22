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

  test("lists workspace sessions, switches history, starts a new chat and shows stats", async ({ page }) => {
    const sessions = [
      { id: "ses_active", title: "Active chat", agent: "workoverlord", updated_at: 20 },
      { id: "ses_old", title: "Old chat", agent: "workoverlord", updated_at: 10 },
    ];
    let active = "ses_active";
    const selectCalls: string[] = [];
    let newCalls = 0;
    const bootstrap = () => ({
      status: { available: true, workspace: "/tmp/wo-e2e-chat", session_id: active },
      session: sessions.find((s) => s.id === active),
      sessions: [...sessions],
      models: [{ id: "m1", provider_id: "p1", model_id: "m1", name: "Model One" }],
      model: { id: "m1", provider_id: "p1" },
      messages:
        active === "ses_active"
          ? [
              { id: "a1", role: "user", text: "active question" },
              { id: "a2", role: "assistant", text: "active reply" },
            ]
          : active === "ses_old"
            ? [{ id: "o1", role: "assistant", text: "old reply" }]
            : [],
    });
    await page.route("**/api/v1/chat/bootstrap", (route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(bootstrap()) }),
    );
    await page.route("**/api/v1/chat/sessions/*/select", async (route) => {
      const parts = new URL(route.request().url()).pathname.split("/");
      const id = decodeURIComponent(parts[parts.length - 2]);
      selectCalls.push(id);
      active = id;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ session: sessions.find((s) => s.id === id) }),
      });
    });
    await page.route("**/api/v1/chat/sessions", async (route) => {
      if (route.request().method() !== "POST") {
        await route.continue();
        return;
      }
      newCalls++;
      const fresh = { id: "ses_new_5", title: "New chat", agent: "workoverlord", updated_at: 30 };
      sessions.unshift(fresh);
      active = fresh.id;
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({ session: fresh }),
      });
    });

    await openApp(page);
    await page.getByTestId("chat").click();
    await expect(page.getByTestId("chat-messages")).toContainText("active reply");
    await expect(page.getByTestId("chat-stats")).toContainText("2 msgs");

    const sessionSelect = page.getByRole("combobox", { name: "Session" });
    await sessionSelect.click();
    await page.getByRole("option", { name: /Old chat/ }).click();
    await expect.poll(() => selectCalls).toEqual(["ses_old"]);
    await expect(page.getByTestId("chat-messages")).toContainText("old reply");
    await expect(page.getByTestId("chat-stats")).toContainText("1 msgs");

    await page.getByTestId("chat-new-session").click();
    await expect.poll(() => newCalls).toBe(1);
    await expect(page.getByTestId("chat-messages")).not.toContainText("old reply");
    await expect(page.getByTestId("chat-stats")).toContainText("0 msgs · ~0 tok");
  });

  test("retries the last user message and replies Always to a permission request", async ({ page }) => {
    const bootstrap = {
      status: { available: true, workspace: "/tmp/wo-e2e-chat", session_id: "ses_1" },
      session: { id: "ses_1", title: "Chat", agent: "workoverlord" },
      sessions: [{ id: "ses_1", title: "Chat", agent: "workoverlord" }],
      models: [{ id: "m1", provider_id: "p1", model_id: "m1", name: "Model One" }],
      model: { id: "m1", provider_id: "p1" },
      messages: [
        { id: "h1", role: "user", text: "retry me" },
        { id: "h2", role: "assistant", text: "first answer" },
      ],
    };
    const sent: { text: string }[] = [];
    let permissionBody: { decision?: string } | null = null;
    await page.route("**/api/v1/chat/bootstrap", (route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(bootstrap) }),
    );
    await page.route("**/api/v1/chat/messages", async (route) => {
      sent.push(route.request().postDataJSON());
      const body =
        sent.length === 1
          ? 'event: delta\ndata: {"type":"delta","text":"second answer"}\n\nevent: done\ndata: {"type":"done"}\n\n'
          : 'event: permission\ndata: {"type":"permission","permission":{"id":"perm1","action":"workoverlord_create_note","message":"create?"}}\n\nevent: done\ndata: {"type":"done"}\n\n';
      await route.fulfill({ status: 200, contentType: "text/event-stream", body });
    });
    await page.route("**/api/v1/chat/permissions/perm1", async (route) => {
      permissionBody = route.request().postDataJSON();
      await route.fulfill({ status: 200, contentType: "application/json", body: '{"ok":true}' });
    });

    await openApp(page);
    await page.getByTestId("chat").click();
    await page.getByTestId("chat-retry").click();
    await expect(page.getByTestId("chat-message-assistant").last()).toContainText("second answer");
    expect(sent[0].text).toBe("retry me");

    await page.getByTestId("chat-input").fill("needs permission");
    await page.getByTestId("chat-send").click();
    await expect(page.getByTestId("chat-permission")).toContainText("workoverlord_create_note");
    await page.getByTestId("chat-permission-always").click();
    await expect.poll(() => permissionBody).toMatchObject({ decision: "always" });
    await expect(page.getByTestId("chat-permission")).toHaveCount(0);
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
