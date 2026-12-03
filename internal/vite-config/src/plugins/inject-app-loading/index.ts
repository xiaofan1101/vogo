import type { PluginOption } from 'vite';

import fs from 'node:fs';
import fsp from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { readPackageJSON } from '@vben/node-utils';

/**
 * 用于生成将loading样式注入到项目中
 * 为多app提供loading样式，无需在每个 app -> index.html单独引入
 */
async function viteInjectAppLoadingPlugin(
  isBuild: boolean,
  env: Record<string, any> = {},
  loadingTemplate = 'loading.html',
): Promise<PluginOption | undefined> {
  const loadingHtml = await getLoadingRawByHtmlTemplate(loadingTemplate);
  const { version } = await readPackageJSON(process.cwd());
  const envRaw = isBuild ? 'prod' : 'dev';
  const cachePrefix = `${env.VITE_APP_NAMESPACE}-${version}-${envRaw}`;

  // 页面加载时先按保存的外观显示深浅色，刷新时 loading 不会先亮后暗。规则与 @vben-core/preferences 一致：
  // 太阳/月亮按钮的临时切换优先（切换之后系统没换过深浅色才有效），其次是偏好设置里的外观，「跟随系统」时按系统。
  const injectScript = `
  <script data-app-loading="inject-js">
  (function () {
    function read(key) {
      try {
        var item = JSON.parse(localStorage.getItem(key));
        return item ? item.value : null;
      } catch (error) {
        return null;
      }
    }
    var systemDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
    var mode = read('${cachePrefix}-preferences-theme');
    var temporary = read('${cachePrefix}-preferences-theme-temporary');
    if (temporary && temporary.systemDark === systemDark) mode = temporary.mode;
    document.documentElement.classList.toggle('dark', mode === 'auto' ? systemDark : mode === 'dark');
  })();
</script>
`;

  if (!loadingHtml) {
    return undefined;
  }

  return {
    enforce: 'pre',
    name: 'vite:inject-app-loading',
    transformIndexHtml: {
      handler(html) {
        const re = /<body\s*>/;
        html = html.replace(re, `<body>${injectScript}${loadingHtml}`);
        return html;
      },
      order: 'pre',
    },
  };
}

/**
 * 用于获取loading的html模板
 */
async function getLoadingRawByHtmlTemplate(loadingTemplate: string) {
  // 支持在app内自定义loading模板，模版参考default-loading.html即可
  let appLoadingPath = join(process.cwd(), loadingTemplate);

  if (!fs.existsSync(appLoadingPath)) {
    const __dirname = fileURLToPath(new URL('.', import.meta.url));
    appLoadingPath = join(__dirname, './default-loading.html');
  }

  return await fsp.readFile(appLoadingPath, 'utf8');
}

export { viteInjectAppLoadingPlugin };
