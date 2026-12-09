import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwind from "@tailwindcss/vite";
import { fileURLToPath } from "node:url";

/** Everything the Go server answers rather than the bundle, which in development it still does. */
const server = "http://127.0.0.1:80";

export default defineConfig({
  plugins: [react(), tailwind()],
  // Named, so an import says where a module is rather than where the importer sits.
  resolve: {
    alias: { "@app": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    // One entry per island: one shell, one audience, no routing between them.
    rollupOptions: {
      input: {
        index: fileURLToPath(new URL("./index.html", import.meta.url)),
        login: fileURLToPath(new URL("./login.html", import.meta.url)),
      },
    },
  },
  server: {
    proxy: {
      "/api": server,
      "/oauth": server,
      "/media": server,
      "/agent-access": server,
    },
  },
});
