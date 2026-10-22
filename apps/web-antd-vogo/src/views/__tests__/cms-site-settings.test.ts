import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import cmsLabels from '../../locales/langs/zh-CN/cms.json';
import SiteSettings from '../cms/site/index.vue';

const api = vi.hoisted(() => ({
  appearance: vi.fn(),
  edit: true,
  get: vi.fn(),
  section: vi.fn(),
  seo: vi.fn(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) =>
      codes.some((code) => code === 'cms:site:view' || (api.edit && code === 'cms:site:edit')),
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string) => {
    const value = key
      .replace(/^cms\./, '')
      .split('.')
      .reduce<unknown>(
        (node, part) => (node as Record<string, unknown> | undefined)?.[part],
        cmsLabels,
      );
    return typeof value === 'string' ? value : key;
  },
}));
vi.mock('#/api/cms/site', () => ({
  getCmsSiteApi: api.get,
  saveCmsSiteAppearanceApi: api.appearance,
  saveCmsSiteSectionApi: api.section,
  saveCmsSiteSeoApi: api.seo,
}));

const codes = ['announcement', 'hero', 'features', 'showcase', 'pricing', 'cases', 'cta', 'footer'];
const settings = {
  brandColor: '',
  sections: codes.map((code) => ({
    code,
    configured: false,
    content: '',
    extra: {},
    image: '',
    linkUrl: '',
    status: 1,
    subtitle: '',
    title: '',
    visible: false,
  })),
  seo: { seoDescription: '', seoKeywords: '', seoTitle: '' },
  template: 'clean',
};
const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mount() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(SiteSettings) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

beforeEach(() => {
  vi.clearAllMocks();
  api.edit = true;
  api.get.mockImplementation(async () => structuredClone(settings));
  api.appearance.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('CMS site settings', () => {
  it('renders three templates and every section', async () => {
    const host = await mount();
    expect(host.querySelectorAll('[data-template]')).toHaveLength(3);
    expect(host.querySelectorAll('[data-section-row]')).toHaveLength(8);
    expect(host.textContent).toContain(cmsLabels.site.state.fallback);
    expect(host.textContent).toContain(cmsLabels.site.state.empty);
  });

  it('saves the selected template', async () => {
    const host = await mount();
    host.querySelector<HTMLElement>('[data-template="midnight"]')!.click();
    await flush();
    host.querySelector<HTMLButtonElement>('[data-action="save-appearance"]')!.click();
    await flush();
    expect(api.appearance).toHaveBeenCalledWith({ brandColor: '', template: 'midnight' });
  });

  it('is read-only without the edit permission', async () => {
    api.edit = false;
    const host = await mount();
    expect(host.querySelector('[data-action="save-appearance"]')).toBeNull();
    expect(host.querySelector('[data-action="save-seo"]')).toBeNull();
    host.querySelector<HTMLElement>('[data-template="gradient"]')!.click();
    await flush();
    expect(host.querySelector('[data-template="gradient"]')!.className).not.toContain('is-active');
  });
});
