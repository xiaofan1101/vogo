import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import SectionEditor from '../cms/site/section-editor.vue';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/cms/site', () => ({ saveCmsSiteSectionApi: vi.fn() }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountEditor(overrides: Record<string, unknown>) {
  const host = document.createElement('div');
  document.body.append(host);
  const section = {
    code: 'hero',
    configured: true,
    content: '',
    extra: {},
    image: '',
    linkUrl: '',
    status: 1,
    subtitle: '',
    title: '首屏',
    visible: true,
    ...overrides,
  };
  const app = createApp({ render: () => h(SectionEditor, { open: true, section }) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function mountFeatures(titles: string[]) {
  const items = titles.map((title) => ({ description: '', icon: 'layers', points: [], title }));
  return mountEditor({ code: 'features', extra: { items } });
}

const heads = () => [...document.querySelectorAll<HTMLElement>('[data-item-head]')];
const names = () =>
  [...document.querySelectorAll('[data-item-name]')].map((name) => name.textContent?.trim());
const openTitles = () =>
  [...document.querySelectorAll<HTMLElement>('[data-item-title]')].map(
    (field) => (field instanceof HTMLInputElement ? field : field.querySelector('input')!).value,
  );
const buttons = (label: string) => [
  ...document.querySelectorAll<HTMLButtonElement>(`button[aria-label="${label}"]`),
];

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
});

describe('CMS site section editor', () => {
  it('previews a valid image address', async () => {
    await mountEditor({ image: '/site-assets/vogo/dashboard.png' });
    const preview = document.querySelector<HTMLImageElement>('img.site-image-preview');
    expect(preview?.getAttribute('src')).toBe('/site-assets/vogo/dashboard.png');
  });

  it('collapses list items to their titles and expands one at a time', async () => {
    await mountFeatures(['甲', '乙']);
    expect(names()).toEqual(['甲', '乙']);
    expect(openTitles()).toEqual([]);
    heads()[0]!.click();
    await flush();
    expect(openTitles()).toEqual(['甲']);
    heads()[1]!.click();
    await flush();
    expect(openTitles()).toEqual(['乙']);
  });

  it('reorders list items with edge buttons disabled and keeps the open item open', async () => {
    await mountFeatures(['甲', '乙']);
    expect(buttons('cms.site.moveUp')[0]!.disabled).toBe(true);
    expect(buttons('cms.site.moveDown')[1]!.disabled).toBe(true);
    heads()[0]!.click();
    await flush();
    buttons('cms.site.moveDown')[0]!.click();
    await flush();
    expect(names()).toEqual(['乙', '甲']);
    expect(openTitles()).toEqual(['甲']);
  });

  it('opens a newly added item', async () => {
    await mountFeatures(['甲']);
    [...document.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.includes('cms.site.add'))!
      .click();
    await flush();
    expect(names()).toEqual(['甲', 'cms.site.untitled']);
    expect(openTitles()).toEqual(['']);
  });

  it('does not preview an address the server would reject', async () => {
    await mountEditor({ image: 'javascript:alert(1)' });
    expect(document.querySelector('img.site-image-preview')).toBeNull();
  });
});
