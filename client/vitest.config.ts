import { defineConfig } from "vitest/config";

// Pure logic (layout, viewport, graph index) is tested without a DOM.
// Component-level tests arrive when the Vim engine needs integration coverage.
export default defineConfig({
  test: {
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
