import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it } from 'vitest';

const repoRoot = resolve(__dirname, '../../../../..');

function readRepo(relativePath: string) {
  return readFileSync(resolve(repoRoot, relativePath), 'utf8');
}

describe('generic cms page and block management removal', () => {
  it('removes the admin pages', () => {
    expect(existsSync(resolve(__dirname, '../cms/page'))).toBe(false);
    expect(existsSync(resolve(__dirname, '../cms/block'))).toBe(false);
  });

  it('leaves no route, api, permission, or menu for pages and blocks', () => {
    const sources = [
      'apps/web-antd-vogo/src/router/routes/modules/cms.ts',
      'apps/web-antd-vogo/src/api/cms/cms.ts',
      'apps/web-antd-vogo/src/components/deleted-data-resources.ts',
      'apps/server/manifest/sql/shared.sql',
      'apps/server/internal/middleware/permission.go',
      'apps/server/internal/router/admin/content.go',
    ].map((path) => readRepo(path));

    for (const source of sources) {
      expect(source).not.toMatch(/cms:(page|block):/);
      expect(source).not.toMatch(/\/cms\/(page|block)\b/);
      expect(source).not.toMatch(/\bCms(Page|Block)(List|Add|Edit|Delete|Status)?\b/);
    }
  });
});
