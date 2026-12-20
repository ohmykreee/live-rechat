import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// Chunks that the entry imports statically, so the browser still downloads all
// of them with the first request: nothing here is lazy. Splitting the files
// keeps the entry chunk small and lets each part keep its own cache entry.
const chunkGroups = [
  { name: "vendor-qrcode", test: /node_modules[\\/]qrcode[\\/]/ },
  { name: "vendor-pinyin", test: /node_modules[\\/]pinyin-pro[\\/]/ },
  { name: "vendor-wanakana", test: /node_modules[\\/]wanakana[\\/]/ },
  { name: "vendor-tanstack", test: /node_modules[\\/]@tanstack[\\/]/ },
  // All four dictionaries are loaded with the entry; this keeps their bulk out
  // of the application chunk.
  { name: "i18n", test: /src[\\/]lib[\\/]i18n[\\/]/ },
  // Dependencies of the UI kit. bits-ui itself, the Svelte runtime and the icons
  // stay in the entry chunk on purpose, so these groups only capture their own
  // modules and never pull the runtime in.
  {
    name: "vendor-floating",
    test: /node_modules[\\/]@floating-ui[\\/]/,
    includeDependenciesRecursively: false,
  },
  {
    name: "vendor-tailwind",
    test: /node_modules[\\/](?:tailwind-variants|tailwind-merge)[\\/]/,
    includeDependenciesRecursively: false,
  },
  {
    name: "vendor-ui-utils",
    test: /node_modules[\\/](?:svelte-toolbelt|runed|tabbable|clsx|inline-style-parser|style-to-object)[\\/]/,
    includeDependenciesRecursively: false,
  },
];

// The console build. The overlay has its own config because every overlay
// request must stay below /overlay/: see vite.overlay.config.ts.
export default defineConfig({
  plugins: [
    tailwindcss(),
    svelte(),
    {
      // Keep the go:embed directory valid even when the build output is ignored.
      name: "keep-dist-placeholder",
      writeBundle() {
        writeFileSync(
          fileURLToPath(new URL("./dist/.gitkeep", import.meta.url)),
          "",
        );
      },
    },
    {
      // During `vite dev` both entries share this server. The Go server serves
      // the overlay from /overlay using the built overlay entry.
      name: "serve-overlay-entry",
      configureServer(server) {
        server.middlewares.use((request, _response, next) => {
          const [path, query] = (request.url ?? "").split("?");
          if (path === "/overlay" || path === "/overlay/") {
            request.url = "/overlay.html" + (query ? "?" + query : "");
          }
          next();
        });
      },
    },
  ],
  resolve: {
    alias: {
      $lib: fileURLToPath(new URL("./src/lib", import.meta.url)),
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    assetsDir: "assets",
    rolldownOptions: {
      input: {
        main: fileURLToPath(new URL("./index.html", import.meta.url)),
      },
      output: {
        codeSplitting: {
          groups: chunkGroups,
        },
      },
    },
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8420",
      "/overlay/ws": { target: "ws://127.0.0.1:8420", ws: true },
    },
  },
});
