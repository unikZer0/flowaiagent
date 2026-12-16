import { defineConfig } from "vite";

const backend = process.env.FLOW_BACKEND_ORIGIN ?? "http://localhost:8180";

const proxy = {
  "/healthz": backend,
  "/api/": backend,
  "/webhooks/": backend,
};

export default defineConfig({
  server: { proxy },
  preview: { proxy },
});
