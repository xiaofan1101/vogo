import { oxfmtConfig } from '@vben/oxfmt-config';

import { defineConfig } from 'oxfmt';

/**
 * vogo 自有的前端应用（上游 main 里没有的目录）行宽 100；其余目录沿用上游共享配置的 80，
 * 上游文件保持上游原样，合并上游时不产生纯格式差异。
 * vogo 新增前端应用时登记到这里；没登记的目录按 80 格式化。web/ 以外的文件用仓库根的 oxfmt.config.ts。
 */
const VOGO_OWN_PATHS = ['apps/portal/**', 'apps/web-antd-vogo/**'];

const VOGO_PRINT_WIDTH = 100;

export default defineConfig({
  ...oxfmtConfig,
  overrides: [
    ...(oxfmtConfig.overrides ?? []),
    { files: VOGO_OWN_PATHS, options: { printWidth: VOGO_PRINT_WIDTH } },
  ],
  ignorePatterns: [
    'dist',
    'dev-dist',
    '.local',
    '.claude',
    '.agent',
    '.agents',
    '.codex',
    '.output.js',
    'node_modules',
    '.nvmrc',
    'coverage',
    'CODEOWNERS',
    '.nitro',
    '.output',
    '**/*.svg',
    '**/*.sh',
    'public',
    '.npmrc',
    '*-lock.yaml',
    'skills-lock.json',
  ],
});
