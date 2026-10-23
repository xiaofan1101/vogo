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
  $t: (key: string, params: Record<string, unknown> = {}) => {
    const value = key
      .replace(/^cms\./, '')
      .split('.')
      .reduce<unknown>(
        (node, part) => (node as Record<string, unknown> | undefined)?.[part],
        cmsLabels,
      );
    return typeof value === 'string'
      ? value.replaceAll(/\{(\w+)\}/g, (_, name: string) => String(params[name]))
      : key;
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

function withSection(code: string, overrides: Record<string, unknown>) {
  const data = structuredClone(settings);
  data.sections = data.sections.map((section) =>
    section.code === code ? { ...section, ...overrides } : section,
  );
  return data;
}

function row(host: HTMLElement, code: string) {
  return host.querySelector<HTMLElement>(`[data-section-row="${code}"]`)!;
}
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

async function openTab(host: HTMLElement, label: string) {
  const tab = [...host.querySelectorAll<HTMLElement>('[role="tab"]')].find(
    (element) => element.textContent?.trim() === label,
  );
  expect(tab, `tab ${label}`).toBeDefined();
  tab!.click();
  await flush();
}

describe('CMS site settings', () => {
  it('separates content, appearance and SEO into tabs, opening on page content', async () => {
    const host = await mount();
    const tabs = [...host.querySelectorAll('[role="tab"]')].map((tab) => tab.textContent?.trim());
    expect(tabs).toEqual([cmsLabels.site.sections, cmsLabels.site.appearance, cmsLabels.site.seo]);
    expect(host.querySelectorAll('[data-section-row]')).toHaveLength(8);
    expect(host.textContent).toContain(cmsLabels.site.state.fallback);
    expect(host.textContent).toContain(cmsLabels.site.state.empty);
    expect(host.querySelector('[data-template]')).toBeNull();
    expect(host.querySelector('[data-action="save-seo"]')).toBeNull();
  });

  it('describes each section and only offers the switch where hiding is possible', async () => {
    api.get.mockResolvedValue(
      withSection('features', {
        configured: true,
        extra: { items: [{}, {}] },
        title: '平台能力',
        visible: true,
      }),
    );
    const host = await mount();
    expect(row(host, 'announcement').textContent).toContain(
      cmsLabels.site.sectionDescriptions.announcement,
    );
    expect(row(host, 'announcement').querySelector('[role="switch"]')).toBeNull();
    expect(row(host, 'announcement').textContent).toContain(cmsLabels.site.fill);
    expect(row(host, 'hero').querySelector('[role="switch"]')).toBeNull();
    expect(row(host, 'hero').textContent).toContain(cmsLabels.site.alwaysShown);
    expect(row(host, 'features').querySelector('[role="switch"]')).not.toBeNull();
    expect(row(host, 'features').textContent).toContain('平台能力');
    expect(row(host, 'features').textContent).toContain(
      cmsLabels.site.countLabels.features.replace('{count}', '2'),
    );
  });

  it('hides a filled section from its switch', async () => {
    api.get.mockResolvedValue(
      withSection('features', { configured: true, extra: { items: [{}] }, visible: true }),
    );
    api.section.mockResolvedValue({});
    const host = await mount();
    row(host, 'features').querySelector<HTMLElement>('[role="switch"]')!.click();
    await flush();
    expect(api.section).toHaveBeenCalledWith(
      expect.objectContaining({ code: 'features', status: 2 }),
    );
    expect(api.section.mock.calls[0]![0]).not.toHaveProperty('configured');
  });

  it('applies a preset brand color', async () => {
    const host = await mount();
    await openTab(host, cmsLabels.site.appearance);
    host.querySelector<HTMLElement>('[data-brand-preset="#0f766e"]')!.click();
    await flush();
    host.querySelector<HTMLButtonElement>('[data-action="save-appearance"]')!.click();
    await flush();
    expect(api.appearance).toHaveBeenCalledWith({ brandColor: '#0f766e', template: 'clean' });
  });

  it('previews the search result from the SEO fields', async () => {
    api.get.mockResolvedValue({
      ...structuredClone(settings),
      seo: { seoDescription: '一站式平台', seoKeywords: '', seoTitle: 'Vogo 官网' },
    });
    const host = await mount();
    await openTab(host, cmsLabels.site.seo);
    const preview = host.querySelector('[data-seo-preview]')!;
    expect(preview.textContent).toContain('Vogo 官网');
    expect(preview.textContent).toContain('一站式平台');
  });

  it('saves the selected template from the appearance tab', async () => {
    const host = await mount();
    await openTab(host, cmsLabels.site.appearance);
    expect(host.querySelectorAll('[data-template]')).toHaveLength(3);
    host.querySelector<HTMLElement>('[data-template="midnight"]')!.click();
    await flush();
    host.querySelector<HTMLButtonElement>('[data-action="save-appearance"]')!.click();
    await flush();
    expect(api.appearance).toHaveBeenCalledWith({ brandColor: '', template: 'midnight' });
  });

  it('is read-only without the edit permission', async () => {
    api.edit = false;
    const host = await mount();
    await openTab(host, cmsLabels.site.appearance);
    expect(host.querySelector('[data-action="save-appearance"]')).toBeNull();
    host.querySelector<HTMLElement>('[data-template="gradient"]')!.click();
    await flush();
    expect(host.querySelector('[data-template="gradient"]')!.className).not.toContain('is-active');
    await openTab(host, cmsLabels.site.seo);
    expect(host.querySelector('[data-action="save-seo"]')).toBeNull();
  });
});
