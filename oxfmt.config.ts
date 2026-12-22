// @ts-ignore
import webConfig from './web/oxfmt.config.ts';

/**
 * web/ 以外的文件（server、agent、docker、docs、scripts）用这份配置，行宽 100；web/ 有自己的 oxfmt.config.ts。
 * 仓库根没有 node_modules，在根目录运行 web/node_modules/.bin/oxfmt <文件>。
 */
export default {
  ...webConfig,
  ignorePatterns: [
    '**/node_modules',
    '.agents',
    '.claude',
    'skills-lock.json',
    'web',
    // 后端生成器的输出，Go 测试逐字节比对，格式化后会对不上。
    'docs/vogo/generated/admin-api-contract.md',
    'server/internal/router/admin-openapi.json',
  ],
  printWidth: 100,
};
