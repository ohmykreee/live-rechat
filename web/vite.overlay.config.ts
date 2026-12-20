import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// The overlay is a separate build because its base path differs from the
// console. Everything it loads is emitted under dist/overlay, so the built
// page only requests /overlay/assets, /overlay/favicon.svg and /overlay/ws.
export default defineConfig({
  base: "/overlay/",
  plugins: [tailwindcss(), svelte()],
  resolve: {
    alias: {
      $lib: fileURLToPath(new URL("./src/lib", import.meta.url)),
    },
  },
  build: {
    outDir: "dist/overlay",
    emptyOutDir: true,
    assetsDir: "assets",
    rolldownOptions: {
      input: fileURLToPath(new URL("./overlay.html", import.meta.url)),
    },
  },
});
