import type { BlockItem } from '../api';

import { describe, expect, it } from 'vitest';

import { copy } from '../copy';
import { footerView, heroView, navItems, toSectionMap } from './content';

function block(code: string, overrides: Partial<BlockItem> = {}): BlockItem {
  return {
    code,
    content: '',
    extra: {},
    id: code,
    image: '',
    linkUrl: '',
    pageSlug: 'home',
    sort: 0,
    status: 1,
    subtitle: '',
    title: '',
    ...overrides,
  };
}

describe('site content fallbacks', () => {
  it('builds a welcoming hero from the site name when the tenant has no hero', () => {
    const hero = heroView(undefined, 'Nova 教育');
    expect(hero.title).toBe('Nova 教育');
    expect(hero.subtitle).toContain('Nova 教育');
    expect(hero.primaryAction).toEqual({ text: copy.registerMember, url: '/member' });
    expect(hero.secondaryAction).toEqual({ text: copy.memberLogin, url: '/member' });
    expect(hero.highlights).toEqual([]);
  });

  it('keeps configured hero content and fills only missing parts', () => {
    const hero = heroView(
      block('hero', {
        extra: { highlights: ['隔离'], primaryAction: { text: '试用', url: '/trial' } },
        title: '标题',
      }),
      'Nova 教育',
    );
    expect(hero.title).toBe('标题');
    expect(hero.primaryAction).toEqual({ text: '试用', url: '/trial' });
    expect(hero.secondaryAction.url).toBe('/member');
    expect(hero.highlights).toEqual(['隔离']);
  });

  it('always renders a copyright footer', () => {
    expect(footerView(undefined, 'Nova 教育', 2026)).toEqual({
      columns: [],
      copyright: '© 2026 Nova 教育',
      icp: '',
      summary: '',
    });
  });

  it('links only to sections and pages that have content', () => {
    const empty = navItems({
      adminEntry: false,
      hasArticles: false,
      hasDocs: false,
      memberMenus: [],
      sections: {},
    });
    expect(empty.map((item) => item.to)).toEqual(['/', '/member']);

    const full = navItems({
      adminEntry: true,
      hasArticles: true,
      hasDocs: true,
      memberMenus: [],
      sections: toSectionMap([block('features'), block('pricing'), block('cases')]),
    });
    expect(full.map((item) => item.to)).toEqual([
      '/',
      '/#features',
      '/#pricing',
      '/#cases',
      '/news',
      '/docs',
      '/member',
      '/admin/',
    ]);
  });
});
