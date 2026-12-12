import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

const target = process.env.ROOMTONE_DEV_API ?? 'http://127.0.0.1:8080';

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': { target },
      '/healthz': { target },
      '/readyz': { target },
    },
  },
  build: { target: 'es2022', assetsInlineLimit: 0 },
});
