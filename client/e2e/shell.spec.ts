import { spawn } from "node:child_process";
import { expect, test } from "./fixtures";
import { camera, canvasPut, cleanupPrefix, openApp, runPrefix } from "./helpers";

const P = runPrefix("Shell");

function runBinary(
  args: string[],
  env: Record<string, string> = {},
): Promise<{ code: number | null; output: string }> {
  return new Promise((resolve) => {
    const child = spawn("../bin/workoverlord", args, {
      cwd: process.cwd(),
      env: { ...process.env, ...env },
    });
    let output = "";
    child.stdout.on("data", (d: Buffer) => (output += d.toString()));
    child.stderr.on("data", (d: Buffer) => (output += d.toString()));
    const timer = setTimeout(() => {
      child.kill("SIGKILL");
      resolve({ code: null, output: `${output}\n(timed out)` });
    }, 10_000);
    child.on("exit", (code) => {
      clearTimeout(timer);
      resolve({ code, output });
    });
  });
}

test.describe("shell: single binary, SPA fallback, overlays, single instance", () => {
  test.afterAll(async ({ api }) => {
    await cleanupPrefix(api, P);
  });

  test("serves the app and the health endpoint from one binary", async ({ page, api }) => {
    const health = await api.get("/healthz");
    expect(health.status()).toBe(200);
    expect(await health.json()).toEqual({ status: "ok" });

    await openApp(page);
    await expect(page.locator("header")).toContainText("WorkOverlord");
    await expect(page.getByTestId("status-mode")).toHaveText("NORMAL");
    await expect(page.getByTestId("status-title")).toHaveText("no selection");
  });

  test("deep links serve the SPA shell with no-cache", async ({ api }) => {
    const res = await api.get("/notes/some/deep-link");
    expect(res.status()).toBe(200);
    expect(res.headers()["content-type"] ?? "").toContain("text/html");
    expect(res.headers()["cache-control"]).toBe("no-cache");
    expect(await res.text()).toContain('id="root"');
  });

  test("unknown API paths never fall back to the shell", async ({ api }) => {
    const res = await api.get("/api/v1/does-not-exist");
    expect(res.status()).toBe(404);
    expect(res.headers()["content-type"] ?? "").not.toContain("text/html");
  });

  test("hashed assets are cached immutably", async ({ api }) => {
    const index = await (await api.get("/")).text();
    const asset = index.match(/\/assets\/[^"']+\.js/)?.[0];
    expect(asset, "index.html should reference a hashed JS asset").toBeTruthy();

    const res = await api.get(asset!);
    expect(res.status()).toBe(200);
    expect(res.headers()["cache-control"]).toContain("immutable");
    expect(res.headers()["content-type"] ?? "").toContain("javascript");
  });

  test("help and overlay bars never resize the canvas", async ({ page }) => {
    await openApp(page);
    const map = page.getByTestId("map");
    const before = await map.boundingBox();

    await page.keyboard.press("?");
    await expect(page.getByText("Keyboard shortcuts")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByText("Keyboard shortcuts")).toHaveCount(0);

    await page.keyboard.press("/");
    await expect(page.getByTestId("picker-input")).toBeVisible();
    await expect(page.getByTestId("picker-input")).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("picker-input")).toHaveCount(0);

    await page.keyboard.press(":");
    await expect(page.getByTestId("picker-input")).toBeVisible();
    await expect(page.getByTestId("picker-input")).toBeFocused();
    await page.keyboard.press("Escape");

    expect(await map.boundingBox()).toEqual(before);
  });

  test("Ctrl+a arranges; plain a is inert", async ({ page }) => {
    await openApp(page);
    let puts = 0;
    page.on("request", (r) => {
      if (r.url().includes("/api/v1/canvas/nodes") && r.method() === "PUT") puts++;
    });

    await page.keyboard.press("a");
    expect(puts).toBe(0);
    await expect(page.getByTestId("status-pending")).toHaveText("—");

    const put = canvasPut(page);
    await page.keyboard.press("Control+a");
    await put;
  });

  test("a second launch detects the running instance and exits 0", async () => {
    const result = await runBinary(["--no-open"], {
      ADDR: "127.0.0.1:8791",
      DB_PATH: "/tmp/wo-e2e.db",
      BLOB_DIR: "/tmp/wo-e2e-blobs",
    });

    expect(result.output).toContain("already running");
    expect(result.code).toBe(0);
  });

  test("--version prints the build version and exits", async () => {
    const result = await runBinary(["--version"]);
    expect(result.code).toBe(0);
    expect(result.output).toMatch(/^workoverlord \S+/);
  });

  test("first launch centres the world origin", async ({ page }) => {
    await openApp(page);
    const box = await page.getByTestId("map").boundingBox();
    expect(box).toBeTruthy();
    const cam = await camera(page);
    expect(cam.zoom).toBe(1);
    expect(cam.x).toBeCloseTo(box!.width / 2, 0);
    expect(cam.y).toBeCloseTo(box!.height / 2, 0);
  });
});
