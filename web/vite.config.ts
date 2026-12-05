import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [
    tailwindcss(),
    svelte(),
    {
      // Keep the go:embed directory valid even when the build output is ignored.
      name: 'keep-dist-placeholder',
      writeBundle() {
        writeFileSync(fileURLToPath(new URL('./dist/.gitkeep', import.meta.url)), '');
      }
    },
    {
      // The console and the overlay are separate HTML entries. The Go server
      // maps /overlay to overlay.html; mirror that during `vite dev`.
      name: 'serve-overlay-entry',
      configureServer(server) {
        server.middlewares.use((request, _response, next) => {
          const [path, query] = (request.url ?? '').split('?');
          if (path === '/overlay' || path === '/overlay/') {
            request.url = '/overlay.html' + (query ? '?' + query : '');
          }
          next();
        });
      }
    }
  ],
  resolve: {
    alias: {
      $lib: fileURLToPath(new URL('./src/lib', import.meta.url))
    }
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    assetsDir: 'assets',
    rollupOptions: {
      input: {
        main: fileURLToPath(new URL('./index.html', import.meta.url)),
        overlay: fileURLToPath(new URL('./overlay.html', import.meta.url))
      }
    }
  },
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8420',
      '/ws': { target: 'ws://127.0.0.1:8420', ws: true }
    }
  }
});
