import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/accounts': 'http://localhost:8080',
      '/transfers': 'http://localhost:8080',
      '/tenants': 'http://localhost:8080',
      '/payout-batches': 'http://localhost:8080',
      '/webhooks': 'http://localhost:8080',
      '/mock-webhook': 'http://localhost:8080',
      '/system': 'http://localhost:8080',
    },
  },
});
