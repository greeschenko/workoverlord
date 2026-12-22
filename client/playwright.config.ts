import { defineConfig } from "@playwright/test";

const PORT = 8791;

// Acceptance runs against the compiled single binary (SPA embedded), on a
// throwaway database. `make acceptance` builds it first.
export default defineConfig({
  testDir: "./e2e",
  timeout: 30_000,
  fullyParallel: false,
  workers: 1,
  reporter: [["list"]],
  use: {
    baseURL: `http://127.0.0.1:${PORT}`,
    trace: "retain-on-failure",
  },
  webServer: {
    command:
      "rm -f /tmp/wo-e2e.db*; rm -rf /tmp/wo-e2e-blobs /tmp/wo-e2e-backups; cd .. && " +
      `ADDR=127.0.0.1:${PORT} DB_PATH=/tmp/wo-e2e.db BLOB_DIR=/tmp/wo-e2e-blobs ` +
      `LINK_PREVIEW=stub OPENCODE_BIN=/nonexistent-opencode CHAT_DIR=/tmp/wo-e2e-chat ` +
      `BACKUP_DIR=/tmp/wo-e2e-backups BACKUP_INTERVAL_HOURS=0 ./bin/workoverlord --no-open`,
    url: `http://127.0.0.1:${PORT}/healthz`,
    reuseExistingServer: false,
    timeout: 30_000,
  },
});
