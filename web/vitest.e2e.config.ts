import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

// End-to-end tests drive Playwright against a built live-rechat executable.
// Files run one at a time because each one starts its own app and browser.
export default defineConfig({
  resolve: {
    alias: {
      $lib: fileURLToPath(new URL("./src/lib", import.meta.url)),
    },
  },
  test: {
    environment: "node",
    include: ["tests/e2e/**/*.test.ts"],
    fileParallelism: false,
    sequence: { concurrent: false },
    testTimeout: 180_000,
    hookTimeout: 180_000,
  },
});
