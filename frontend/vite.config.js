import { defineConfig } from "vite";

const backend = process.env.FLOW_BACKEND_ORIGIN ?? "http://localhost:8180";
const allowedHosts = process.env.PUBLIC_BASE_URL
  ? [new URL(process.env.PUBLIC_BASE_URL).hostname]
  : [];

const proxy = {
  "/healthz": backend,
  "/api/": { target: backend, changeOrigin: false },
  "/webhooks/": { target: backend, changeOrigin: false },
};

export default defineConfig({
  server: { proxy, allowedHosts },
  preview: { proxy, allowedHosts },
});
