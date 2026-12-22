import type { Page } from "@playwright/test";
import { expect, test } from "./fixtures";
import {
  cleanupPrefix,
  createNote,
  expectTitle,
  openApp,
  reloadApp,
  runPrefix,
} from "./helpers";

const P = runPrefix("Reminders");

interface FakeNotificationRecord {
  title: string;
  body: string;
  tag: string;
}

// Replace window.Notification with a deterministic recorder: Playwright can
// assert what the app would have shown without depending on OS notification
// permissions or a real notification daemon.
async function installFakeNotifications(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const notifications: FakeNotificationRecord[] = [];
    (window as unknown as { __woNotifications: FakeNotificationRecord[] }).__woNotifications =
      notifications;
    const FakeNotification = function (
      this: unknown,
      title: string,
      options?: NotificationOptions,
    ) {
      notifications.push({
        title,
        body: options?.body ?? "",
        tag: options?.tag ?? "",
      });
    } as unknown as {
      permission: NotificationPermission;
      requestPermission: () => Promise<NotificationPermission>;
    };
    FakeNotification.permission = "default";
    FakeNotification.requestPermission = () => {
      FakeNotification.permission = "granted";
      return Promise.resolve("granted");
    };
    Object.defineProperty(window, "Notification", {
      value: FakeNotification,
      configurable: true,
      writable: true,
    });
  });
}

async function notificationTitles(page: Page): Promise<FakeNotificationRecord[]> {
  return page.evaluate(
    () => (window as unknown as { __woNotifications?: FakeNotificationRecord[] }).__woNotifications ?? [],
  );
}

test.describe("reminders and browser notifications", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("due task reminds via SSE, notifies once with permission, and snooze persists", async ({
    page,
    api,
  }) => {
    await installFakeNotifications(page);
    const title = `${P} overdue`;
    await openApp(page);
    const bell = page.getByTestId("reminders");
    const before = Number(await bell.getAttribute("data-reminder-count"));

    // Written through the API without reloading: graph.changed refreshes the
    // snapshot, and the reminders projection follows.
    await createNote(api, {
      title,
      type: "task",
      task: {
        status: "pending",
        importance: 4,
        effort_min: 15,
        due_at: new Date(Date.now() - 10 * 60_000).toISOString(),
      },
    });
    await expect
      .poll(async () => Number(await bell.getAttribute("data-reminder-count")))
      .toBeGreaterThan(before);

    await bell.click();
    const dialog = page.getByTestId("reminders-dialog");
    await expect(dialog).toBeVisible();
    const row = dialog.getByTestId("reminder-row").filter({ hasText: title });
    await expect(row).toBeVisible();
    await expect(row).toContainText(/overdue/i);

    await dialog.getByTestId("reminder-enable").click();
    await expect(dialog.getByTestId("reminder-permission")).toContainText(/enabled/i);
    await expect
      .poll(async () => (await notificationTitles(page)).length)
      .toBeGreaterThan(0);
    const shown = await notificationTitles(page);
    expect(shown.some((n) => n.title === `Overdue: ${title}`)).toBe(true);
    expect(shown.find((n) => n.title.includes(title))?.tag).toContain("|");

    // Snooze hides the row immediately and survives a reload.
    await row.getByTestId("reminder-snooze").click();
    await expect(
      dialog.getByTestId("reminder-row").filter({ hasText: title }),
    ).toHaveCount(0);

    await reloadApp(page);
    await page.getByTestId("reminders").click();
    const again = page.getByTestId("reminders-dialog");
    await expect(again).toBeVisible();
    await expect(
      again.getByTestId("reminder-row").filter({ hasText: title }),
    ).toHaveCount(0);
  });

  test("reminders stop at the 24h horizon and Focus selects the task", async ({ page, api }) => {
    const soonTitle = `${P} soon`;
    const farTitle = `${P} far`;
    await createNote(api, {
      title: soonTitle,
      type: "task",
      task: {
        status: "pending",
        importance: 3,
        effort_min: 10,
        due_at: new Date(Date.now() + 30 * 60_000).toISOString(),
      },
    });
    await createNote(api, {
      title: farTitle,
      type: "task",
      task: {
        status: "pending",
        importance: 3,
        effort_min: 10,
        due_at: new Date(Date.now() + 30 * 60 * 60_000).toISOString(),
      },
    });
    await openApp(page);
    await page.getByTestId("reminders").click();
    const dialog = page.getByTestId("reminders-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("reminder-row").filter({ hasText: farTitle })).toHaveCount(0);
    const row = dialog.getByTestId("reminder-row").filter({ hasText: soonTitle });
    await expect(row).toBeVisible();
    await row.getByTestId("reminder-focus").click();
    await expect(dialog).toHaveCount(0);
    await expectTitle(page, soonTitle);
  });
});
