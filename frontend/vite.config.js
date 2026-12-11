import { defineConfig } from "vite";

const backend = process.env.FLOW_BACKEND_ORIGIN ?? "http://localhost:8180";

export default defineConfig({
  preview: {
    proxy: {
      "/healthz": backend,
      "/api/": backend,
      "/webhooks/": backend,
    },
  },
});
