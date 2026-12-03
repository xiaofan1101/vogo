import { defineConfig } from '@vben/vite-config';

export default defineConfig(async () => {
  return {
    application: {
      // 不在入口脚本头部注入上游模板的版权注释（取自根 package.json 的上游作者和主页）。
      license: false,
    },
    vite: {
      preview: {
        proxy: {
          '/api': {
            changeOrigin: true,
            target: 'http://127.0.0.1:8888',
            ws: true,
          },
        },
      },
      server: {
        proxy: {
          '/api': {
            changeOrigin: true,
            target: 'http://127.0.0.1:8888',
            ws: true,
          },
        },
      },
    },
  };
});
