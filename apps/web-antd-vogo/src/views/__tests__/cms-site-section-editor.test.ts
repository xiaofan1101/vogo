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

  it('reorders list items with edge buttons disabled', async () => {
    const item = (title: string) => ({ description: '', icon: 'layers', points: [], title });
    await mountEditor({ code: 'features', extra: { items: [item('甲'), item('乙')] } });
    const titles = () =>
      [...document.querySelectorAll<HTMLElement>('[data-item-title]')].map(
        (field) =>
          (field instanceof HTMLInputElement ? field : field.querySelector('input')!).value,
      );
    const buttons = (label: string) => [
      ...document.querySelectorAll<HTMLButtonElement>(`button[aria-label="${label}"]`),
    ];
    expect(titles()).toEqual(['甲', '乙']);
    expect(buttons('cms.site.moveUp')[0]!.disabled).toBe(true);
    expect(buttons('cms.site.moveDown')[1]!.disabled).toBe(true);
    buttons('cms.site.moveDown')[0]!.click();
    await flush();
    expect(titles()).toEqual(['乙', '甲']);
  });

  it('does not preview an address the server would reject', async () => {
    await mountEditor({ image: 'javascript:alert(1)' });
    expect(document.querySelector('img.site-image-preview')).toBeNull();
  });
});
