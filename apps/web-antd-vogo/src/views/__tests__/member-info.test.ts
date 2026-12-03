import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(join(process.cwd(), 'apps/web-antd-vogo/src', relativePath), 'utf8');
}

describe('member info', () => {
  it('keeps member register time and register ip in member details', () => {
    const apiSource = readSource('api/member/member.ts');
    const viewSource = [
      readSource('views/member/list/index.vue'),
      readSource('views/member/list/components/member-editor.vue'),
    ].join('\n');

    expect(apiSource).toContain('registerAt: string');
    expect(apiSource).toContain('registerIp: string');
    expect(viewSource).not.toMatch(/dataIndex: ['"]registerAt['"]/);
    expect(viewSource).not.toMatch(/dataIndex: ['"]registerIp['"]/);
    expect(viewSource).toContain('member.list.registerAt');
    expect(viewSource).toContain('member.list.registerIp');
    expect(viewSource).toContain('selectedMember.registerAt');
    expect(viewSource).toContain('selectedMember.registerIp');
  });

  it('shows the agreed legal versions and time read-only in member details', () => {
    const apiSource = readSource('api/member/member.ts');
    const editor = readSource('views/member/list/components/member-editor.vue');

    for (const field of ['termsVersion', 'privacyVersion', 'legalAcceptedAt']) {
      expect(apiSource).toContain(`${field}: string`);
      expect(editor).toContain(`member.list.${field}`);
      expect(editor).toContain(`selectedMember.${field}`);
      expect(editor).not.toContain(`form.${field}`);
    }
  });

  it('generates user ids and uploads cropped avatar attachments', () => {
    const apiSource = readSource('api/member/member.ts');
    const viewSource = [
      readSource('views/member/list/index.vue'),
      readSource('views/member/list/components/member-editor.vue'),
    ].join('\n');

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
