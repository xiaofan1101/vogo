import { readdirSync } from 'node:fs';
import { join } from 'node:path';

// 表格列既可以定义在页面中，也可以由独立的 TypeScript 模块提供。
export function listSourceFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return ['__tests__', 'node_modules'].includes(entry.name) ? [] : listSourceFiles(path);
    }
    return /\.(?:ts|vue)$/.test(entry.name) && !entry.name.endsWith('.d.ts') ? [path] : [];
  });
}
