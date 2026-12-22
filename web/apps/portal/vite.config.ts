import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5178,
    proxy: {
      '/api': {
        changeOrigin: false,
        target: 'http://127.0.0.1:8888',
      },
    },
  },
});
