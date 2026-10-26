import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('post members', () => {
  it('lists the accounts holding a post from the post list', () => {
    const membersSource = readSource('../system/post/members.vue');
    const listSource = readSource('../system/post/index.vue');

    expect(membersSource).toContain('filters: JSON.stringify({ postId: props.post.id })');
    expect(listSource).toContain('<PostMembers v-model:open="membersOpen" :post="membersPost" />');
    expect(listSource).toContain('v-access:code="\'system:user:list\'"');
  });
});
