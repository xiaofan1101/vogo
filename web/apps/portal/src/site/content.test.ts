import type { BlockItem } from '../api';

import { describe, expect, it } from 'vitest';

import { copy } from '../copy';
import { footerView, heroView, navItems, toSectionMap } from './content';

function block(code: string, overrides: Partial<BlockItem> = {}): BlockItem {
  return {
    code,
    content: '',
    extra: {},
    image: '',
    linkUrl: '',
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

  const noFooterSettings = { copyrightOwner: '', icp: '', serviceEmail: '', servicePhone: '' };

  it('always renders a copyright footer', () => {
    expect(footerView(undefined, { ...noFooterSettings, siteName: 'Nova 教育' }, 2026)).toEqual({
      columns: [],
      copyright: '© 2026 Nova 教育',
      icp: '',
      serviceEmail: '',
      servicePhone: '',
      summary: '',
    });
  });

  it('uses the footer settings for the copyright owner, ICP number and support contacts', () => {
    const footer = footerView(
      undefined,
      {
        copyrightOwner: 'Nova 教育科技有限公司',
        icp: '京ICP备1号',
        serviceEmail: 'help@nova.example.com',
        servicePhone: '400-000-0000',
        siteName: 'Nova 教育',
      },
      2026,
    );
    expect(footer).toMatchObject({
      copyright: '© 2026 Nova 教育科技有限公司',
      icp: '京ICP备1号',
      serviceEmail: 'help@nova.example.com',
      servicePhone: '400-000-0000',
    });
  });

  it('links only to sections and pages that have content', () => {
    const empty = navItems({
      adminEntry: false,
      developerPortal: false,
      hasArticles: false,
      hasDocs: false,
      memberMenus: [],
      sections: {},
    });
    // 会员中心从页头的登录入口进，不出现在导航里。
    expect(empty.map((item) => item.to)).toEqual(['/']);

    const full = navItems({
      adminEntry: true,
      developerPortal: true,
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
      '/developers',
      '/admin/',
    ]);
  });
});
