import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('member info', () => {
  it('shows member register time and register ip', () => {
    const apiSource = readSource('../../api/member/member.ts');
    const viewSource = readSource('../member/list/index.vue');

    expect(apiSource).toContain('registerAt: string');
    expect(apiSource).toContain('registerIp: string');
    expect(viewSource).toMatch(/dataIndex: ['"]registerAt['"]/);
    expect(viewSource).toMatch(/dataIndex: ['"]registerIp['"]/);
    expect(viewSource).toContain('注册时间');
    expect(viewSource).toContain('注册IP');
  });

  it('generates user ids and uploads cropped avatar attachments', () => {
    const apiSource = readSource('../../api/member/member.ts');
    const viewSource = readSource('../member/list/index.vue');

    expect(apiSource).toContain('avatarAttachmentId: string');
    expect(apiSource).toContain('avatarUrl: string');
    expect(apiSource).toContain('uploadMemberAvatarApi');
    expect(viewSource).toContain('保存后自动生成');
    expect(viewSource).toContain('VCropper');
    expect(viewSource).toContain('uploadMemberAvatarApi');
    expect(viewSource).not.toContain('v-model:value="form.userId"');
    expect(viewSource).not.toContain('v-model:value="form.avatar"');
    expect(viewSource).not.toContain('请输入头像地址');
  });
});
