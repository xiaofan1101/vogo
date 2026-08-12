import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(join(process.cwd(), 'apps/web-antd-vogo/src', relativePath), 'utf8');
}

describe('member info', () => {
  it('shows member register time and register ip', () => {
    const apiSource = readSource('api/member/member.ts');
    const viewSource = readSource('views/member/list/index.vue');

    expect(apiSource).toContain('registerAt: string');
    expect(apiSource).toContain('registerIp: string');
    expect(viewSource).toMatch(/dataIndex: ['"]registerAt['"]/);
    expect(viewSource).toMatch(/dataIndex: ['"]registerIp['"]/);
    expect(viewSource).toContain('member.list.registerAt');
    expect(viewSource).toContain('member.list.registerIp');
  });

  it('generates user ids and uploads cropped avatar attachments', () => {
    const apiSource = readSource('api/member/member.ts');
    const viewSource = readSource('views/member/list/index.vue');

    expect(apiSource).toContain('avatarAttachmentId: string');
    expect(apiSource).toContain('avatarUrl: string');
    expect(apiSource).toContain('uploadMemberAvatarApi');
    expect(viewSource).toContain('member.list.saveGenerated');
    expect(viewSource).toContain('VCropper');
    expect(viewSource).toContain('uploadMemberAvatarApi');
    expect(viewSource).not.toContain('v-model:value="form.userId"');
    expect(viewSource).not.toContain('v-model:value="form.avatar"');
    expect(viewSource).not.toContain(`:placeholder="$t('member.list.avatar')"`);
  });
});
