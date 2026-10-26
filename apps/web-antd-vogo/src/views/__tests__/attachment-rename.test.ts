import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { renamedFileName, splitFileName } from '../system/attachment/attachment-rename';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('attachment rename and batch download', () => {
  it('edits only the name and keeps the extension', () => {
    expect(splitFileName('季度报告.final.PDF')).toEqual({ ext: '.PDF', stem: '季度报告.final' });
    expect(splitFileName('README')).toEqual({ ext: '', stem: 'README' });
    // 与后端一致：以点开头的文件名整体是后缀，例如 .gitignore。
    expect(splitFileName('.gitignore')).toEqual({ ext: '.gitignore', stem: '' });
    expect(renamedFileName('backend', '.gitignore')).toBe('backend.gitignore');
    expect(renamedFileName('  年度总结 ', '.PDF')).toBe('年度总结.PDF');
    expect(renamedFileName('   ', '.pdf')).toBe('');
    expect(renamedFileName('dir/name', '.pdf')).toBe('');
  });

  it('packs the selected files with one request', () => {
    const api = readSource('../../api/system/attachment.ts');
    const page = readSource('../system/attachment/index.vue');

    expect(api).toContain("'/admin/attachment/download'");
    expect(api).toContain("paramsSerializer: 'brackets'");
    expect(api).toContain("requestClient.post('/admin/attachment/rename', { id, name })");
    expect(page).toContain('downloadAttachmentsApi(batchSelectedIds.value)');
    expect(page).toContain('v-access:code="\'system:attachment:rename\'"');
  });
});
