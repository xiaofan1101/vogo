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

  it('serves the developer center and its agreement', () => {
    const router = createPortalRouter(createMemoryHistory());
    expect(router.resolve('/developers').name).toBe('developers');
    expect(router.resolve('/developers/docs/openapi:job:trigger').params.code).toBe(
      'openapi:job:trigger',
    );
    expect(router.resolve('/developers/apps/42').params.id).toBe('42');
    expect(router.resolve('/legal/developer').matched[0]?.props.default).toEqual({
      kind: 'developer',
    });
  });

  it('serves the user agreement and privacy policy pages', () => {
    const router = createPortalRouter(createMemoryHistory());
    const terms = router.resolve('/legal/terms');
    const privacy = router.resolve('/legal/privacy');
    expect(terms.name).toBe('legal-terms');
    expect(privacy.name).toBe('legal-privacy');
    expect(terms.matched[0]?.props.default).toEqual({ kind: 'terms' });
    expect(privacy.matched[0]?.props.default).toEqual({ kind: 'privacy' });
  });

  it('sends every other path to the not-found page', () => {
    const router = createPortalRouter(createMemoryHistory());
    for (const path of ['/no-such-page', '/news/a/b', '/legal/cookies', '/admin-x']) {
      expect(router.resolve(path).name).toBe('not-found');
    }
    expect(routes.at(-1)?.name).toBe('not-found');
    expect(router.resolve('/news/abc').name).toBe('news-detail');
  });

  it('returns members to the member page after authorization', () => {
    const source = readFileSync(resolve(import.meta.dirname, 'MemberAuthPanel.vue'), 'utf8');
    expect(source).not.toContain('#member');
    expect(source).toContain("'/member'");
  });
});
