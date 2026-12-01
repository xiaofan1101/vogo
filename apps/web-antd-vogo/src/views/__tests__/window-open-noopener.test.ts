import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

import { describe, expect, it } from 'vitest';

// 新窗口一律经 openWindow 打开（默认 noopener、noreferrer）：直接 window.open 的外部页面能通过 window.opener
// 把后台标签页改成钓鱼页（反向标签页劫持）。只有 openWindow 自己的实现可以调用 window.open。
const ROOTS = ['apps/web-antd-vogo/src', 'apps/portal/src', 'packages'];
const ALLOWED = new Set(['packages/@core/base/shared/src/utils/window.ts']);

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (name === 'node_modules' || name === 'dist' || name === '__tests__') return [];
    if (statSync(path).isDirectory()) return sourceFiles(path);
    return /\.(ts|vue|tsx)$/.test(name) && !name.endsWith('.test.ts') ? [path] : [];
  });
}

describe('window.open', () => {
  it('is only called by openWindow', () => {
    const offenders = ROOTS.flatMap((root) => sourceFiles(root))
      .filter((file) => !ALLOWED.has(relative('.', file)))
      .filter((file) => /window\.open\(/.test(readFileSync(file, 'utf8')))
      .map((file) => relative('.', file));
    expect(offenders).toEqual([]);
  });
});
