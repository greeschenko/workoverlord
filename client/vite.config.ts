import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The client talks to the Go API. In development Vite proxies /api to the
// local server, so the browser sees a single origin and no CORS is needed;
// the same SPA later runs inside Tauri's webview (sidecar HTTP).
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/healthz": "http://localhost:8080",
    },
  },
});
