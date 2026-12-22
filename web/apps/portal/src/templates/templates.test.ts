import type { SiteTemplate } from '../site/templates';
import type { SiteState } from '../site/use-site';

import { createApp, h, nextTick, reactive } from 'vue';
import { createMemoryHistory } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { createPortalRouter } from '../router';
import { fullBlocks, siteState } from '../site/__fixtures__/home';
import { templateRegistry } from './registry';

const mocked = vi.hoisted(() => ({ state: undefined as unknown }));

vi.mock('../site/use-site', () => ({
  useSite: () => ({
    load: async () => {},
    siteName: () => (mocked.state as SiteState).site?.systemName ?? '',
    state: mocked.state,
  }),
}));
vi.mock('../member/use-member', () => ({
  useMember: () => ({
    load: async () => {},
    state: { menus: [], notices: [], pointsLogs: [], balanceLogs: [] },
  }),
}));

const TEMPLATES: SiteTemplate[] = ['clean', 'gradient', 'midnight'];
const HOME_SECTIONS = [
  'announcement',
  'hero',
  'features',
  'showcase',
  'pricing',
  'cases',
  'news',
  'cta',
];
const cleanup: (() => void)[] = [];

async function render(template: SiteTemplate, state: SiteState) {
  mocked.state = reactive({ ...state, template });
  const { Home, Layout } = templateRegistry[template];
  const router = createPortalRouter(createMemoryHistory());
  await router.push('/');
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(Layout, null, { default: () => h(Home) }) });
  app.use(router);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  return host;
}

function sectionsOf(host: HTMLElement) {
  return [...host.querySelectorAll<HTMLElement>('[data-section]')].map(
    // 选择器限定了 data-section，属性一定存在。
    (element) => element.dataset.section ?? '',
  );
}

afterEach(() => cleanup.splice(0).forEach((dispose) => dispose()));

describe.each(TEMPLATES)('%s template', (template) => {
  it('renders every section for a full fixture', async () => {
    const host = await render(
      template,
      siteState({ blocks: fullBlocks, name: 'Vogo SaaS 平台', withArticles: true }),
    );
    expect(sectionsOf(host)).toEqual(expect.arrayContaining([...HOME_SECTIONS, 'footer']));
    expect(host.textContent).toContain('一套系统，交付每一个租户');
    expect(host.textContent).toContain('京ICP备1号');
    expect(host.querySelector('a[href="https://beian.miit.gov.cn/"]')?.textContent).toBe(
      '京ICP备1号',
    );
    expect(host.querySelector('a[href="tel:400-000-0000"]')).not.toBeNull();
    expect(host.querySelector('a[href="mailto:help@nova.example.com"]')).not.toBeNull();
  });

  it('renders sections in the shared order', async () => {
    const host = await render(
      template,
      siteState({ blocks: fullBlocks, name: 'Vogo SaaS 平台', withArticles: true }),
    );
    expect(sectionsOf(host)).toEqual([...HOME_SECTIONS, 'footer']);
  });

  it('renders only fallback hero and footer for an empty tenant', async () => {
    const host = await render(template, siteState({ blocks: [], name: 'Nova 教育' }));
    expect(sectionsOf(host).toSorted()).toEqual(['footer', 'hero']);
    expect(host.textContent).not.toContain('Vogo');
    const heroLinks = [...host.querySelectorAll<HTMLAnchorElement>('[data-section="hero"] a')];
    expect(heroLinks.map((link) => link.getAttribute('href'))).toEqual(['/member', '/member']);
  });

  it('always links the user agreement and privacy policy in the footer', async () => {
    for (const state of [
      siteState({ blocks: [], name: 'Nova 教育' }),
      siteState({ blocks: fullBlocks, name: 'Vogo SaaS 平台', withArticles: true }),
    ]) {
      const host = await render(template, state);
      const links = [...host.querySelectorAll<HTMLAnchorElement>('[data-section="footer"] a')].map(
        (link) => link.getAttribute('href'),
      );
      expect(links).toEqual(expect.arrayContaining(['/legal/terms', '/legal/privacy']));
    }
  });

  it('applies brand color variable', async () => {
    const host = await render(
      template,
      siteState({ blocks: [], brandColor: '#10b981', name: 'Nova' }),
    );
    expect(
      host.querySelector<HTMLElement>(`.tpl-${template}`)!.style.getPropertyValue('--brand'),
    ).toBe('#10b981');
  });

  it('ignores unknown icon names', async () => {
    const blocks = [
      {
        ...fullBlocks.find((block) => block.code === 'features')!,
        extra: { items: [{ icon: 'rocket', title: '火箭' }] },
      },
    ];
    const host = await render(template, siteState({ blocks, name: 'Nova' }));
    const card = host.querySelector('[data-section="features"]')!;
    expect(card.textContent).toContain('火箭');
    expect(card.querySelector('svg')).toBeNull();
  });

  it('hides a features section whose items are empty', async () => {
    const blocks = [
      { ...fullBlocks.find((block) => block.code === 'features')!, extra: { items: [] } },
    ];
    const host = await render(template, siteState({ blocks, name: 'Nova' }));
    expect(sectionsOf(host)).not.toContain('features');
  });
});

describe('gradient template', () => {
  it('splits the hero title for gradient emphasis', async () => {
    const hero = {
      ...fullBlocks.find((block) => block.code === 'hero')!,
      title: '让每一个租户的业务，上线更快',
    };
    const host = await render('gradient', siteState({ blocks: [hero], name: 'Nova' }));
    const title = host.querySelector('[data-section="hero"] h1')!;
    expect(title.textContent).toBe('让每一个租户的业务，上线更快');
    expect(title.querySelector('[data-emphasis]')!.textContent).toBe('上线更快');
  });

  it('keeps a title without separators as a single emphasis', async () => {
    const hero = { ...fullBlocks.find((block) => block.code === 'hero')!, title: 'Nova 教育' };
    const host = await render('gradient', siteState({ blocks: [hero], name: 'Nova' }));
    expect(host.querySelector('[data-section="hero"] [data-emphasis]')!.textContent).toBe(
      'Nova 教育',
    );
  });
});

describe('midnight template', () => {
  it('uses bento spans for the first and fourth feature', async () => {
    const host = await render('midnight', siteState({ blocks: fullBlocks, name: 'Nova' }));
    const cards = [...host.querySelectorAll<HTMLElement>('[data-section="features"] article')];
    expect(cards.map((card) => card.dataset.span)).toEqual(['2', '1', '1', '2', '1', '1']);
  });
});
