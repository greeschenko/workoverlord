import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The client talks to the Go API. In development Vite proxies /api to the
// local server, so the browser sees a single origin and no CORS is needed;
// the same SPA later runs inside Tauri's webview (sidecar HTTP).
export default defineConfig({
  plugins: [react()],
  build: {
    // The body editor (CodeMirror + vim) is lazy-loaded into its own chunk;
    // the shell still carries MUI. Both are expected to be large for a
    // desktop app, so the default 500 kB warning is noise here.
    chunkSizeWarningLimit: 800,
  },
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/healthz": "http://localhost:8080",
    },
  },
});
