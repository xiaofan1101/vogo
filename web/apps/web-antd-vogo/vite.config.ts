import { defineConfig } from '@vben/vite-config';

export default defineConfig(async () => {
  return {
    application: {
      // 不在入口脚本头部注入上游模板的版权注释（取自根 package.json 的上游作者和主页）。
      license: false,
    },
    vite: {
      build: {
        // 共享配置的目标是 es2015，但页面用了 ES2020 的 BigInt 字面量（如 9223372036854775807n），
        // 它无法降级，构建时会逐处提示。.browserslistrc 覆盖的浏览器都支持 ES2020，这里只抬高主应用的目标。
        target: 'es2020',
      },
      preview: {
        proxy: {
          '/api': {
            changeOrigin: false,
            target: 'http://127.0.0.1:8888',
            ws: true,
          },
        },
      },
      server: {
        proxy: {
          '/api': {
            changeOrigin: false,
            target: 'http://127.0.0.1:8888',
            ws: true,
          },
        },
      },
    },
  };
});
