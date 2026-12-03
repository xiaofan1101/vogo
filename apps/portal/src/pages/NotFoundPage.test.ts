import type { SiteTemplate } from '../site/templates';
import type { SiteState } from '../site/use-site';

import { createApp, h, nextTick, reactive } from 'vue';
import { createMemoryHistory, RouterView } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { copy } from '../copy';
import { createPortalRouter } from '../router';
import { siteState } from '../site/__fixtures__/home';
import { templateRegistry } from '../templates/registry';

const mocked = vi.hoisted(() => ({ state: undefined as unknown }));

vi.mock('../site/use-site', () => ({
  useSite: () => ({
    load: async () => {},
    siteName: () => (mocked.state as SiteState).site?.systemName ?? '',
    state: mocked.state,
  }),
}));
vi.mock('../member/use-member', () => ({
  useMember: () => ({ load: async () => {}, state: { menus: [] } }),
}));

const TEMPLATES: SiteTemplate[] = ['clean', 'gradient', 'midnight'];
const cleanup: (() => void)[] = [];

/** 与 App.vue 相同：当前模板的布局包住路由页面。 */
async function renderAt(template: SiteTemplate, path: string) {
  mocked.state = reactive({ ...siteState({ blocks: [], name: 'Nova 教育' }), template });
  const router = createPortalRouter(createMemoryHistory());
  await router.push(path);
  const { Layout } = templateRegistry[template];
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(Layout, null, { default: () => h(RouterView) }) });
  app.use(router);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await vi.waitFor(() =>
    expect(host.querySelector('[data-not-found], [data-section="hero"]')).not.toBeNull(),
  );
  return { host, router };
}

function robots() {
  return document.head.querySelector<HTMLMetaElement>('meta[name="robots"]')?.content;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.head.querySelectorAll('meta[name]').forEach((meta) => meta.remove());
});

describe.each(TEMPLATES)('%s template not-found page', (template) => {
  it('shows the 404 view inside the template layout with a link back home', async () => {
    const { host } = await renderAt(template, '/no-such-page/deep');

    const view = host.querySelector<HTMLElement>('[data-not-found]')!;
    expect(view.closest(`.tpl-${template}`)).not.toBeNull();
    expect(view.querySelector('h1')?.textContent).toBe(copy.notFound);
    const home = [...view.querySelectorAll('a')].find((link) => link.textContent === copy.backHome);
    expect(home?.getAttribute('href')).toBe('/');
    // 模板的页头和页脚照常显示。
    expect(host.querySelector('header')).not.toBeNull();
    expect(host.querySelector('[data-section="footer"]')).not.toBeNull();
  });

  it('marks the page noindex and clears it after going home', async () => {
    const { host, router } = await renderAt(template, '/missing');
    expect(robots()).toBe('noindex');
    expect(document.title).toBe(`${copy.notFound} - Nova 教育`);

    await router.push('/');
    await vi.waitFor(() => expect(host.querySelector('[data-section="hero"]')).not.toBeNull());
    await nextTick();
    expect(robots()).toBeUndefined();
    expect(document.title).toBe('Nova 教育');
  });
});
