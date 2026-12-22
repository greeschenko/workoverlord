import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "@playwright/test";

const here = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.resolve(here, "../..");
const PORT = 8794;

// README screenshot run. Deliberately separate from the acceptance suite:
// it uses a throwaway demo DB and writes docs/screenshots/*.png.
export default defineConfig({
  testDir: here,
  testMatch: /capture\.spec\.ts/,
  timeout: 90_000,
  fullyParallel: false,
  workers: 1,
  reporter: [["list"]],
  use: {
    baseURL: `http://127.0.0.1:${PORT}`,
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
    colorScheme: "dark",
    trace: "off",
  },
  webServer: {
    command:
      `rm -f /tmp/wo-shots.db*; rm -rf /tmp/wo-shots-blobs /tmp/wo-shots-backups; ` +
      `ADDR=127.0.0.1:${PORT} DB_PATH=/tmp/wo-shots.db BLOB_DIR=/tmp/wo-shots-blobs ` +
      `OPENCODE_BIN=/nonexistent-opencode CHAT_DIR=/tmp/wo-e2e-chat ` +
      `BACKUP_DIR=/tmp/wo-shots-backups BACKUP_INTERVAL_HOURS=0 ./bin/workoverlord --no-open`,
    cwd: rootDir,
    url: `http://127.0.0.1:${PORT}/healthz`,
    reuseExistingServer: false,
    timeout: 30_000,
  },
});
