import type { SiteMetaSource } from './page-meta';

import { createApp, defineComponent, h, nextTick, reactive, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { copy } from '../copy';
import {
  applyPageMeta,
  homePageMeta,
  joinTitle,
  notFoundPage,
  sitePageMeta,
  usePageMeta,
} from './page-meta';

const mocked = vi.hoisted(() => ({ state: undefined as unknown as Record<string, unknown> }));

vi.mock('./use-site', () => ({
  useSite: () => ({
    load: async () => {},
    siteName: () => (mocked.state.site as undefined | { systemName: string })?.systemName ?? '',
    state: mocked.state,
  }),
}));

const SITE: SiteMetaSource = {
  description: '面向教育机构的一体化平台',
  homeTitle: '',
  name: 'Nova 教育',
  slogan: '让每一堂课更高效',
};

function metaContent(name: string) {
  return document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content;
}

afterEach(() => {
  document.head.querySelectorAll('meta[name]').forEach((meta) => meta.remove());
  document.body.replaceChildren();
});

describe('page titles and descriptions', () => {
  it('joins the page name and the site name and skips blank parts', () => {
    expect(joinTitle('用户协议', 'Nova 教育')).toBe('用户协议 - Nova 教育');
    expect(joinTitle(' ', 'Nova 教育')).toBe('Nova 教育');
    expect(joinTitle('用户协议', '')).toBe('用户协议');
  });

  it('titles the home page with the site name and its slogan or description', () => {
    expect(homePageMeta(SITE)).toEqual({
      description: '面向教育机构的一体化平台',
      title: 'Nova 教育 - 让每一堂课更高效',
    });
    expect(homePageMeta({ ...SITE, slogan: '' }).title).toBe(
      'Nova 教育 - 面向教育机构的一体化平台',
    );
    expect(homePageMeta({ ...SITE, description: '', slogan: '' })).toEqual({
      description: '',
      title: 'Nova 教育',
    });
    // 后台“首页 SEO”填写了页面标题时原样使用。
    expect(homePageMeta({ ...SITE, homeTitle: 'Nova 教育官网' }).title).toBe('Nova 教育官网');
  });

  it('titles other pages with the page name before the site name', () => {
    expect(sitePageMeta({ description: '新版本摘要', name: '版本发布' }, SITE)).toEqual({
      description: '新版本摘要',
      noindex: undefined,
      title: '版本发布 - Nova 教育',
    });
    expect(sitePageMeta({ name: copy.member }, SITE).description).toBe(SITE.description);
    expect(sitePageMeta({ name: copy.member }, { ...SITE, description: '' }).description).toBe(
      SITE.slogan,
    );
    expect(sitePageMeta(notFoundPage(), SITE)).toMatchObject({
      noindex: true,
      title: `${copy.notFound} - Nova 教育`,
    });
  });

  it('writes the title, description and robots tags and removes stale ones', () => {
    applyPageMeta({ description: '摘要', noindex: true, title: '页面不存在 - Nova' });
    expect(document.title).toBe('页面不存在 - Nova');
    expect(metaContent('description')).toBe('摘要');
    expect(metaContent('robots')).toBe('noindex');

    applyPageMeta({ description: '', title: 'Nova' });
    expect(document.title).toBe('Nova');
    expect(metaContent('description')).toBeUndefined();
    expect(metaContent('robots')).toBeUndefined();

    // 标题为空（站点还没有名称）时不清空 index.html 的默认标题。
    applyPageMeta({ title: '' });
    expect(document.title).toBe('Nova');
  });

  it('follows reactive page data and site content', async () => {
    mocked.state = reactive({
      page: { seoDescription: '', seoTitle: '' },
      sections: { hero: { subtitle: '让每一堂课更高效' } },
      site: { systemName: 'Nova 教育' },
    });
    const name = ref('加载中');
    const app = createApp(
      defineComponent({
        setup() {
          usePageMeta(() => ({ name: name.value }));
          return () => h('p');
        },
      }),
    );
    app.mount(document.createElement('div'));
    expect(document.title).toBe('加载中 - Nova 教育');
    expect(metaContent('description')).toBe('让每一堂课更高效');

    name.value = '版本发布';
    (mocked.state.page as { seoDescription: string }).seoDescription = '站点描述';
    await nextTick();
    expect(document.title).toBe('版本发布 - Nova 教育');
    expect(metaContent('description')).toBe('站点描述');
    app.unmount();
  });
});
