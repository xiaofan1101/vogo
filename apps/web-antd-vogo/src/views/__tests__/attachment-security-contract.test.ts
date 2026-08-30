import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('attachment security contract', () => {
  it('does not expose internal attachment storage locators in the list contract', () => {
    const api = readSource('../../api/system/attachment.ts');

    expect(api).not.toMatch(/\n\s+url: string;/);
    expect(api).not.toMatch(/\n\s+path: string;/);
    expect(api).toContain('signAttachmentUrlApi');
  });

  it('removes the obsolete public prefix configuration and status field', () => {
    const configPage = readSource('../system/config/index.vue');
    const storagePage = readSource('../system/storage/index.vue');
    const statusApi = readSource('../../api/system/status.ts');
    const zhLocale = readSource('../../locales/langs/zh-CN/system.json');
    const enLocale = readSource('../../locales/langs/en-US/system.json');

    for (const source of [configPage, storagePage, statusApi, zhLocale, enLocale]) {
      expect(source).not.toContain('publicPrefix');
      expect(source).not.toContain('localAccessPrefix');
    }
    expect(storagePage).not.toContain('system.texts.publicPath');
  });
});
