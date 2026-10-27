import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('member editor password', () => {
  it('asks for a password only when adding a member', () => {
    const editor = readSource('../system/../member/list/components/member-editor.vue');
    // 修改已有会员的密码走「重置密码」（单独的权限），编辑表单不再提供密码。
    expect(editor).toMatch(/v-if="!selectedMember"[\s\S]{0,200}data-field="password"/);
  });
});
