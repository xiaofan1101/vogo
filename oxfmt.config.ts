import { oxfmtConfig } from '@vben/oxfmt-config';

import { defineConfig } from 'oxfmt';

/**
 * vogo 自有目录（上游 main 里没有的目录）行宽 100；其余目录沿用上游共享配置的 80，
 * 上游文件保持上游原样，合并上游时不产生纯格式差异。
 * vogo 新增顶层目录时登记到这里；没登记的目录按 80 格式化。
 */
const VOGO_OWN_PATHS = [
  'apps/agent/**',
  'apps/docker/**',
  'apps/portal/**',
  'apps/server/**',
  'apps/web-antd-vogo/**',
  'docs/vogo/**',
  'scripts/ci/**',
  'scripts/tests/**',
  'scripts/vogo/**',
];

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
    '.nitro',
    '.output',
    '**/*.svg',
    '**/*.sh',
    'public',
    '.npmrc',
    '*-lock.yaml',
    'skills-lock.json',
    'apps/server/internal/router/admin-openapi.json',
    // 后端生成器的输出，Go 测试逐字节比对，格式化后会对不上。
    'docs/vogo/generated/admin-api-contract.md',
  ],
});
