import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import GalleryPage from '../index.vue';

const state = vi.hoisted(() => ({
  list: vi.fn(),
  tenantId: 'tenant_a',
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/stores', () => ({
  useUserStore: () => ({ userInfo: { tenantId: state.tenantId } }),
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/api/system/gallery', () => ({
  createGalleryImageApi: vi.fn(),
  deleteGalleryImagesApi: vi.fn(),
  getGalleryListApi: state.list,
  updateGalleryImageApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(GalleryPage) });
  app.use(Antd);
  // Record the permission code on the element so the test can check which code guards it.
  app.directive('access', {
    mounted(el: HTMLElement, binding: { value: string }) {
      el.dataset.access = binding.value;
    },
  });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

const farFuture = Math.floor(Date.now() / 1000) + 3600;

function image(overrides: Record<string, unknown> = {}) {
  return {
    createdAt: '2026-12-01 10:00:00',
    createdBy: '7',
    createdByName: 'Alice',
    editable: true,
    expiresAt: farFuture,
    id: '1',
    name: 'Sunrise',
    sort: 0,
    source: 'tenant',
    status: 1,
    updatedAt: '',
    updatedBy: '',
    updatedByName: '',
    url: 'https://files.example.com/sunrise.jpg',
    ...overrides,
  };
}

const builtIn = image({
  createdAt: '',
  createdBy: '',
  createdByName: '',
  editable: false,
  id: '9',
  name: 'Aurora',
  source: 'platform',
  url: 'https://files.example.com/aurora.jpg',
});

function cards() {
  return [...document.querySelectorAll<HTMLElement>('.gallery-card')];
}

function buttonCodes(card: HTMLElement) {
  return [...card.querySelectorAll<HTMLElement>('button[data-access]')].map(
    (button) => button.dataset.access,
  );
}

function segmentedOption(label: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-segmented-item')].find(
    (option) => option.textContent?.trim() === label,
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  state.tenantId = 'tenant_a';
  vi.clearAllMocks();
});

describe('gallery page', () => {
  it('lets a tenant manage its own images but only view built-in ones', async () => {
    state.list.mockImplementation(async ({ source }: { source: string }) =>
      source === 'platform' ? { items: [builtIn], total: 1 } : { items: [image()], total: 1 },
    );
    await mountPage();

    expect(state.list).toHaveBeenLastCalledWith(expect.objectContaining({ source: 'tenant' }));
    expect(buttonCodes(cards()[0]!)).toEqual(['system:gallery:edit', 'system:gallery:delete']);
    expect(document.querySelector('[data-access="system:gallery:add"]')).not.toBeNull();

    segmentedOption('gallery.platformImages')!.click();
    await flush();

    expect(state.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 1, source: 'platform', status: undefined }),
    );
    const [card] = cards();
    expect(card!.textContent).toContain('Aurora');
    expect(card!.textContent).toContain('gallery.builtIn');
    expect(card!.querySelector('[data-gallery-actions]')).toBeNull();
    expect(card!.querySelectorAll('button[data-access]')).toHaveLength(0);
    expect(document.querySelector('[data-access="system:gallery:add"]')).toBeNull();
  });

  it('shows the platform tenant a single editable list without source tabs', async () => {
    state.tenantId = 'default';
    state.list.mockResolvedValue({
      items: [{ ...builtIn, editable: true }],
      total: 1,
    });
    await mountPage();

    expect(document.querySelector('.ant-segmented')).toBeNull();
    const [card] = cards();
    expect(card!.textContent).toContain('gallery.builtIn');
    expect(buttonCodes(card!)).toEqual(['system:gallery:edit', 'system:gallery:delete']);
  });

  it('reloads the list for fresh urls before previewing an image about to expire', async () => {
    const expiring = image({ expiresAt: Math.floor(Date.now() / 1000) + 10 });
    const refreshed = image({ url: 'https://files.example.com/sunrise-fresh.jpg' });
    state.list
      .mockResolvedValueOnce({ items: [expiring], total: 1 })
      .mockResolvedValueOnce({ items: [refreshed], total: 1 });
    await mountPage();

    cards()[0]!.querySelector<HTMLButtonElement>('.gallery-card__cover')!.click();
    await flush();

    expect(state.list).toHaveBeenCalledTimes(2);
    expect(document.querySelector<HTMLImageElement>('.ant-image-img')?.getAttribute('src')).toBe(
      refreshed.url,
    );
  });

  it('replaces an unavailable cover with an accessible placeholder and keeps the file name', async () => {
    state.list.mockResolvedValue({ items: [image()], total: 1 });
    await mountPage();
    const cover = cards()[0]!.querySelector('.gallery-card__cover')!;
    cover.querySelector('img')!.dispatchEvent(new Event('error'));
    await nextTick();
    expect(cover.querySelector('img')).toBeNull();
    expect(cover.querySelector('[role="img"]')?.getAttribute('aria-label')).toBe('Sunrise');
    expect(cover.querySelector('[title]')?.getAttribute('title')).toBe('Sunrise');
  });

  it('previews without reloading while urls are still valid', async () => {
    state.list.mockResolvedValue({ items: [image()], total: 1 });
    await mountPage();

    cards()[0]!.querySelector<HTMLButtonElement>('.gallery-card__cover')!.click();
    await flush();

    expect(state.list).toHaveBeenCalledTimes(1);
    expect(document.querySelector<HTMLImageElement>('.ant-image-img')?.getAttribute('src')).toBe(
      image().url,
    );
  });
});
