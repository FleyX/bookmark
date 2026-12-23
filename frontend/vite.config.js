import { readFileSync } from "node:fs";
import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

const backend = `http://127.0.0.1:${process.env.BACKEND_PORT || 8088}`;

// Serve the same version file the Go binary embeds, including in standalone builds.
const versionFile = new URL("../backend/version.json", import.meta.url);
const siteVersion = {
  name: "site-version",
  configureServer(server) {
    server.middlewares.use((req, res, next) => {
      if (req.url?.split("?")[0] !== "/static/version.json") return next();
      res.setHeader("Content-Type", "application/json");
      res.end(readFileSync(versionFile));
    });
  },
  generateBundle() {
    this.emitFile({ type: "asset", fileName: "static/version.json", source: readFileSync(versionFile) });
  },
};

export default defineConfig({
  plugins: [vue(), siteVersion],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    host: "0.0.0.0",
    port: Number(process.env.FRONTEND_PORT || 4531),
    strictPort: true,
    proxy: {
      "/bookmark/api": backend,
      "/files/public/": backend,
      "/static/img/default-website-icon.svg": backend,
    },
  },
});
