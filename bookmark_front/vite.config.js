import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

const backend = `http://127.0.0.1:${process.env.BACKEND_PORT || 8088}`;

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    host: "127.0.0.1",
    port: Number(process.env.FRONTEND_PORT || 4531),
    strictPort: true,
    proxy: {
      "/bookmark/api": backend,
      "/files/public/": backend,
      "/static/img/default-website-icon.svg": backend,
    },
  },
});
