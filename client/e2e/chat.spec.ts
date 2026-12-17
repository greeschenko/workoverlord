import { expect, test } from "./fixtures";
import { openApp } from "./helpers";

test.describe("embedded OpenCode chat", () => {
  test("shows a clear disabled state when OpenCode is not available", async ({ page }) => {
    await openApp(page);
    await page.getByTestId("chat").click();
    await expect(page.getByTestId("chat-panel")).toBeVisible();
    await expect(page.getByTestId("chat-unavailable")).toContainText(/not found|not available/i);
    await page.getByTestId("chat-close").click();
    await expect(page.getByTestId("chat-panel")).toHaveCount(0);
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
