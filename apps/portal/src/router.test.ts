import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { createMemoryHistory } from 'vue-router';

import { describe, expect, it } from 'vitest';

import { createPortalRouter, routes } from './router';

describe('portal routes', () => {
  it('routes the member authorization callback to the member page', async () => {
    const router = createPortalRouter(createMemoryHistory());
    await router.push('/auth/member/callback?flow=1&ticket=t');
    const callback = router.currentRoute.value;
    expect(callback.name).toBe('member-callback');
    expect(callback.query).toEqual({ flow: '1', ticket: 't' });
    expect(router.resolve('/member').name).toBe('member');
    const component = (name: string) => routes.find((route) => route.name === name)?.component;
    expect(component('member-callback')).toBe(component('member'));
  });

  it('exposes news and document detail routes by slug', () => {
    const router = createPortalRouter(createMemoryHistory());
    expect(router.resolve('/news/abc').params.slug).toBe('abc');
    expect(router.resolve('/news/abc').name).toBe('news-detail');
    expect(router.resolve('/docs/guide').params.slug).toBe('guide');
    expect(router.resolve('/news').name).toBe('news');
    expect(router.resolve('/docs').name).toBe('docs');
  });

  it('returns members to the member page after authorization', () => {
    const source = readFileSync(resolve(__dirname, 'MemberAuthPanel.vue'), 'utf8');
    expect(source).not.toContain('#member');
    expect(source).toContain("'/member'");
  });
});
