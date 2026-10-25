import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const viewsRoot = join(process.cwd(), 'apps/web-antd-vogo/src/views');

function vueFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return name === '__tests__' ? [] : vueFiles(path);
    return name.endsWith('.vue') ? [path] : [];
  });
}

describe('disabled status value', () => {
  it('uses 2 for disabled everywhere, matching the server', () => {
    const offenders = vueFiles(viewsRoot).filter((file) =>
      /:value="0"\s*>\s*\{\{\s*\$t\('system\.texts\.disabled'\)/.test(readFileSync(file, 'utf8')),
    );
    expect(offenders.map((file) => file.slice(viewsRoot.length + 1))).toEqual([]);
  });
});
