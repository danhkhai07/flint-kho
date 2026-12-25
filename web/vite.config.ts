import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';

const file = (path: string) => fileURLToPath(new URL(path, import.meta.url));

// "demo" swaps the way requests are sent: to the Go program inside the browser instead of a server.
export default defineConfig(({ mode }) => ({
  base: './', // addresses are read from <base href>, which the server sets
  resolve: { alias: { '#transport': file(mode === 'demo' ? './src/demo/transport.ts' : './src/shared/transport.ts') } },
  define: { __BUILD__: JSON.stringify(Date.now().toString(36)) },
  server: { host: '127.0.0.1', proxy: { '/api': 'http://127.0.0.1:5250' } },
  build: {
    rollupOptions: {
      input: { app: file('./index.html'), sw: file('./src/sw.ts') },
      output: { entryFileNames: (chunk) => (chunk.name === 'sw' ? 'sw.js' : 'assets/[name]-[hash].js') },
    },
  },
}));
