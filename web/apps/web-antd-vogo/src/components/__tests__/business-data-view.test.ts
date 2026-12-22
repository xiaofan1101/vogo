import type { PropType } from 'vue';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import BusinessDataView from '../business-data-view.vue';
import { deletedFieldText } from '../deleted-data-resources';

const api = vi.hoisted(() => ({
  list: vi.fn(),
  preview: vi.fn(),
  restore: vi.fn(),
  purge: vi.fn(),
  confirm: vi.fn(),
}));
const granted = ref<string[]>([]);

vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/api/system/deleted-data', () => ({
  getDeletedDataListApi: api.list,
  previewDeletedDataApi: api.preview,
  restoreDeletedDataApi: api.restore,
  purgeDeletedDataApi: api.purge,
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key, $te: () => true }));
vi.mock('ant-design-vue', () => ({
  message: { success: vi.fn() },
  Modal: { confirm: api.confirm },
}));

interface RecordRow {
  id: string;
}
interface RowSelection {
  onChange: (keys: string[], rows: RecordRow[]) => void;
}

const Table = defineComponent({
  name: 'ATable',
  inheritAttrs: false,
  props: {
    columns: { required: true, type: Array as PropType<{ width: number }[]> },
    dataSource: { required: true, type: Array as PropType<RecordRow[]> },
    rowSelection: { default: undefined, type: Object as PropType<RowSelection> },
  },
  setup(props, { slots }) {
    return () =>
      h(
        'div',
        {
          class: 'records',
          'data-widths': props.columns.map((c) => c.width).join(','),
        },
        props.dataSource.map((record) =>
          h('div', [
            h('span', { class: 'record-id' }, record.id),
            props.rowSelection &&
              h('input', {
                type: 'checkbox',
                'aria-label': `select-${record.id}`,
                onChange: () => props.rowSelection?.onChange([record.id], [record]),
              }),
            slots.bodyCell?.({ column: { key: 'action' }, record }),
          ]),
        ),
      );
  },
});
const cleanups: (() => void)[] = [];
const restored = vi.fn();

type SlotOverrides = Record<string, (() => ReturnType<typeof h>) | undefined>;

function createView(overrides: Record<string, unknown> = {}, slotOverrides?: () => SlotOverrides) {
  const element = document.createElement('div');
  document.body.append(element);
  const app = createApp(() =>
    h(
      BusinessDataView,
      {
        resource: 'system:user',
        title: 'Users',
        fields: [{ key: 'username', title: 'Username' }],
        onRestored: restored,
        ...overrides,
      },
      Object.fromEntries(
        Object.entries({
          default: () => h('div', { class: 'normal-records' }, 'normal'),
          search: () => h('input', { 'aria-label': 'normal-search' }),
          summary: () => h('div', { class: 'normal-summary' }, 'summary'),
          actions: () => h('button', { class: 'create-record' }, 'Create'),
          ...slotOverrides?.(),
        }).filter(([, slot]) => slot),
      ),
    ),
  );
  for (const [name, tag] of [
    ['a-select', 'select'],
    ['a-dropdown', 'div'],
    ['a-menu', 'div'],
    ['a-menu-item', 'div'],
    ['a-card', 'div'],
    ['a-form', 'form'],
    ['a-space', 'span'],
    ['a-button', 'button'],
  ] as const) {
    app.component(name, (_, { attrs, slots }) => h(tag, attrs, slots.default?.()));
  }
  app.component('ADrawer', (_, { attrs, emit, slots }) => {
    if (!attrs.open) {
      void nextTick(() => emit('afterOpenChange', false));
      return null;
    }
    return h(
      'aside',
      {
        'data-placement': attrs.placement,
        onKeydown(event: KeyboardEvent) {
          if (attrs.keyboard && event.key === 'Escape') emit('close');
        },
        onClick(event: Event) {
          if (attrs['mask-closable'] && event.target === event.currentTarget) emit('close');
        },
      },
      [slots.title?.(), slots.extra?.(), slots.default?.()],
    );
  });
  app.component('AInput', (_, { attrs }) => h('input', attrs));
  app.component('ATable', Table);
  app.mount(element);
  cleanups.push(() => {
    app.unmount();
    element.remove();
  });
  return element;
}

async function flushPromises() {
  await Promise.resolve();
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

async function showDeleted(element: HTMLElement, value = true) {
  element
    .querySelector<HTMLButtonElement>(
      `[aria-label="${value ? 'deleted-data.open' : 'deleted-data.back'}"]`,
    )!
    .click();
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  granted.value = [];
  api.list.mockResolvedValue({
    viewMode: 'inline',
    items: [{ id: '42', values: { username: 'test' }, deletedAt: '', deletedBy: '' }],
    total: 1,
  });
  api.preview.mockResolvedValue({ records: 1, relatedCount: 2 });
  api.restore.mockResolvedValue(undefined);
});
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
});

describe('business list layout', () => {
  it('lets the page scroll when the space left after tools and pagination is too short', async () => {
    let resize = () => {};
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(notify: () => void) {
          resize = notify;
        }
        disconnect() {}
        observe() {}
      },
    );
    try {
      const host = createView({}, () => ({
        default: () => h('div', { class: 'list-page-items' }),
      }));
      await flushPromises();
      const card = host.firstElementChild!;
      const items = host.querySelector('.list-page-items')!;
      // 同一批数据。缩小窗口或展开统计区后，表体剩余空间太少时退回整页滚动。
      let windowHeight = 820;
      let pageHeight = 1280;
      Object.defineProperty(host, 'clientHeight', { get: () => windowHeight });
      Object.defineProperty(card, 'offsetHeight', { get: () => pageHeight });
      Object.defineProperty(items, 'offsetHeight', { value: 900 });
      const scrollsWithinList = async () => {
        resize();
        await nextTick();
        return card.classList.contains('business-data-view--scroll');
      };
      expect(await scrollsWithinList()).toBe(true);
      windowHeight = 560;
      expect(await scrollsWithinList()).toBe(false);
      windowHeight = 820;
      expect(await scrollsWithinList()).toBe(true);
      pageHeight = 1530;
      expect(await scrollsWithinList()).toBe(false);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe('business deleted-data view', () => {
  it.each([
    [
      'monitor:alert-rule',
      'metric',
      'host.cpu_percent',
      'operations.alert.metrics.host_cpu_percent',
    ],
    ['job-center:alert', 'channel', 'email', 'notification-center.email'],
    ['agent-manager:configuration', 'route_strategy', 'lru', 'task-center.options.route.lru'],
    ['system:attachment', 'driver', 'oss', 'system.texts.storageDriverOss'],
    ['system:attachment', 'name', 'oss', 'oss'],
  ])('shows %s.%s %s in the recycle bin as %s', (resource, key, code, name) => {
    expect(deletedFieldText(resource, key, code)).toBe(name);
  });

  it('reserves space for an order number and gives unknown recycle fields a draggable width', async () => {
    granted.value = ['system:user:deleted:list'];
    const wrapper = createView({
      fields: [
        { key: 'order_no', title: 'Order' },
        { key: 'custom_label', title: 'Label' },
      ],
    });
    await showDeleted(wrapper);
    const widths = wrapper
      .querySelector<HTMLElement>('.records')!
      .dataset.widths!.split(',')
      .map(Number);
    expect(widths[0]).toBeGreaterThanOrEqual(320);
    expect(widths[1]).toBeGreaterThan(0);
  });

  it('switches in place and restores the original mounted form, table and scroll position', async () => {
    granted.value = ['system:user:deleted:list'];
    const wrapper = createView();
    await flushPromises();
    const title = wrapper.querySelector('h1')!;
    const search = wrapper.querySelector('[aria-label="normal-search"]')!;
    expect(title?.textContent).toBe('Users');
    expect(title.compareDocumentPosition(search) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(wrapper.querySelector('.create-record')).not.toBeNull();
    const records = wrapper.querySelector<HTMLElement>('.normal-records')!;
    (search as HTMLInputElement).value = 'draft';
    wrapper.scrollTop = 157;
    await showDeleted(wrapper);
    expect(wrapper.querySelector('h1')?.textContent).toContain('Users');
    expect(wrapper.querySelector('h1')?.textContent).toContain('deleted-data.open');
    expect(wrapper.scrollTop).toBe(0);
    expect(records.parentElement?.style.display).toBe('none');
    expect(search.closest<HTMLElement>('.list-page-toolbar')?.style.display).toBe('none');
    const back = wrapper.querySelector('[aria-label="deleted-data.back"]');
    expect(back).not.toBeNull();
    expect(back?.textContent?.trim()).toBe('deleted-data.back');
    expect(back?.closest('header')).toBe(title.closest('header'));
    wrapper.scrollTop = 35;
    await showDeleted(wrapper, false);
    expect(wrapper.querySelector('.normal-records')).toBe(records);
    expect(records.parentElement?.style.display).not.toBe('none');
    expect(wrapper.querySelector('[aria-label="normal-search"]')).toBe(search);
    expect((search as HTMLInputElement).value).toBe('draft');
    expect(wrapper.scrollTop).toBe(157);
    expect(wrapper.querySelector('.records')).toBeNull();
    expect(restored).not.toHaveBeenCalled();
  });

  it('shows the summary between the title and the search, and hides it with the deleted view', async () => {
    granted.value = ['system:user:deleted:list'];
    const wrapper = createView();
    await flushPromises();
    const title = wrapper.querySelector('h1')!;
    const summary = wrapper.querySelector('.normal-summary')!;
    const search = wrapper.querySelector('[aria-label="normal-search"]')!;
    expect(title.compareDocumentPosition(summary) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(summary.compareDocumentPosition(search) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    await showDeleted(wrapper);
    expect(summary.parentElement?.style.display).toBe('none');
  });

  it('pads the content area itself and places it right after the search bar', async () => {
    const wrapper = createView();
    await flushPromises();
    const body = wrapper.querySelector('.normal-records')!.parentElement!;
    expect(body.classList.contains('business-data-view__body')).toBe(true);
    expect([...body.classList]).toEqual(expect.arrayContaining(['px-5', 'pb-5']));
    // 筛选栏自带上下间距，内容区不再加顶部间距。
    expect(body.classList.contains('pt-4')).toBe(false);
  });

  it('adds top spacing to the content area when the search bar disappears', async () => {
    const showSearch = ref(true);
    const wrapper = createView({}, () => ({
      search: showSearch.value ? () => h('input', { 'aria-label': 'normal-search' }) : undefined,
      actions: undefined,
    }));
    await flushPromises();
    expect(wrapper.querySelector('[aria-label="normal-search"]')).not.toBeNull();
    expect(wrapper.querySelector('.business-data-view__body')!.classList.contains('pt-4')).toBe(
      false,
    );

    showSearch.value = false;
    await flushPromises();
    expect(wrapper.querySelector('[aria-label="normal-search"]')).toBeNull();
    expect(wrapper.querySelector('.business-data-view__body')!.classList.contains('pt-4')).toBe(
      true,
    );
  });

  it('shows page-level buttons in the title bar and hides them with the deleted view', async () => {
    granted.value = ['system:user:deleted:list'];
    const wrapper = createView({}, () => ({
      extra: () => h('button', { class: 'page-refresh' }, 'Refresh'),
    }));
    await flushPromises();
    expect(wrapper.querySelector('header .page-refresh')).not.toBeNull();
    expect(wrapper.querySelector('header [aria-label="deleted-data.open"]')).not.toBeNull();

    await showDeleted(wrapper);
    expect(wrapper.querySelector('.page-refresh')).toBeNull();
  });

  it.each(['right', 'bottom'])(
    'keeps the main list under the %s drawer and locks its mode until close',
    async (viewMode) => {
      granted.value = ['system:user:deleted:list'];
      api.list.mockResolvedValueOnce({ viewMode, items: [], total: 0 });
      const opened = vi.fn();
      const wrapper = createView({ onOpenDeleted: opened });
      const main = wrapper.querySelector('.normal-records')!;
      await showDeleted(wrapper);
      const drawer = wrapper.querySelector('aside')!;
      expect(drawer.dataset.placement).toBe(viewMode);
      expect(drawer.textContent).toContain('Users');
      expect(drawer.textContent).toContain('deleted-data.open');
      expect(main.parentElement?.style.display).not.toBe('none');
      expect(wrapper.querySelector('h1')?.textContent).toBe('Users');
      expect(opened).toHaveBeenCalledOnce();
      drawer.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
      await flushPromises();
      expect(api.list).toHaveBeenCalledTimes(2);
      expect(wrapper.querySelector('aside')).toBe(drawer);
      drawer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
      await flushPromises();
      expect(wrapper.querySelector('aside')).toBeNull();
      expect(wrapper.querySelector('.normal-records')).toBe(main);
      expect(restored).not.toHaveBeenCalled();
      await showDeleted(wrapper);
      expect(wrapper.querySelector('[aria-label="deleted-data.back"]')).not.toBeNull();
      expect(wrapper.querySelector('aside')).toBeNull();
    },
  );

  it('keeps a drawer open while a confirmation is pending and allows the mask after cancel', async () => {
    granted.value = ['system:user:deleted:list', 'system:user:deleted:restore'];
    api.list.mockResolvedValueOnce({ viewMode: 'bottom', items: [{ id: '7' }], total: 1 });
    const wrapper = createView();
    await showDeleted(wrapper);
    const drawer = wrapper.querySelector('aside')!;
    const button = (key: string) =>
      [...drawer.querySelectorAll('button')].find((b) => b.textContent?.trim() === key)!;
    button('deleted-data.restore').click();
    await flushPromises();
    drawer.click();
    drawer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(button('common.collapse').disabled).toBe(true);
    await flushPromises();
    expect(drawer.isConnected).toBe(true);
    api.confirm.mock.calls[0]![0].onCancel();
    await nextTick();
    drawer.click();
    await flushPromises();
    expect(drawer.isConnected).toBe(false);
    expect(api.restore).not.toHaveBeenCalled();
  });

  it('keeps authorized bulk actions visible and disabled until rows are selected', async () => {
    granted.value = [
      'system:user:deleted:list',
      'system:user:deleted:restore',
      'system:user:deleted:purge',
    ];
    const wrapper = createView();
    await showDeleted(wrapper);
    const button = (label: string) =>
      [...wrapper.querySelectorAll('button')].find((item) => item.textContent?.trim() === label)!;
    expect(button('deleted-data.restoreSelected')).toBeDefined();
    expect(button('deleted-data.restoreSelected').disabled).toBe(true);
    expect(button('deleted-data.purgeSelected').disabled).toBe(true);
    button('deleted-data.restoreSelected').click();
    expect(api.preview).not.toHaveBeenCalled();
    const checkbox = wrapper.querySelector<HTMLInputElement>('[aria-label="select-42"]')!;
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change', { bubbles: true }));
    await flushPromises();
    expect(button('deleted-data.restoreSelected').disabled).toBe(false);
    button('deleted-data.restoreSelected').click();
    await flushPromises();
    expect(api.preview).toHaveBeenCalledWith({
      resource: 'system:user',
      targetTenantId: undefined,
      ids: ['42'],
      action: 'restore',
    });
  });

  it('selects an authorized subresource without requiring the first resource grant', async () => {
    granted.value = ['system:dict-data:deleted:list'];
    const wrapper = createView({
      resource: 'system:dict-type',
      resources: ['system:dict-type', 'system:dict-data'],
    });
    await showDeleted(wrapper);
    expect(api.list.mock.calls[0]![0].resource).toBe('system:dict-data');
  });
  it('explains retained history and blocks permanent deletion even with an action grant', async () => {
    granted.value = ['system:user:deleted:list', 'system:user:deleted:purge'];
    api.list.mockResolvedValue({
      viewMode: 'inline',
      items: [
        {
          id: '42',
          values: {},
          deletedAt: '',
          deletedBy: '',
          restoreBlockedReason: 'history',
          purgeBlockedReason: 'history',
        },
      ],
      total: 1,
    });
    const wrapper = createView();
    await showDeleted(wrapper);
    const purge = [...wrapper.querySelectorAll('button')].find(
      (button) => button.textContent === 'deleted-data.purge',
    )!;
    expect(purge.disabled).toBe(true);
    expect(wrapper.textContent).toContain('deleted-data.history');
    purge.click();
    await flushPromises();
    expect(api.preview).not.toHaveBeenCalled();
  });
  it('does not offer or request deleted data without view permission', async () => {
    const wrapper = createView();
    await flushPromises();
    expect(Boolean(wrapper.querySelector('[aria-label="deleted-data.open"]'))).toBe(false);
    expect(Boolean(wrapper.querySelector('.normal-records'))).toBe(true);
    expect(api.list).not.toHaveBeenCalled();
  });

  it('view permission alone exposes records without mutation actions', async () => {
    granted.value = ['system:user:deleted:list'];
    const wrapper = createView();
    await showDeleted(wrapper);
    expect(wrapper.querySelector('.record-id')?.textContent).toBe('42');
    expect(wrapper.textContent).not.toContain('deleted-data.restore');
    expect(wrapper.textContent).not.toContain('deleted-data.purge');
  });

  it('previews restoration and waits for confirmation before mutating', async () => {
    granted.value = ['system:user:deleted:list', 'system:user:deleted:restore'];
    const wrapper = createView();
    await showDeleted(wrapper);
    const restore = [...wrapper.querySelectorAll('button')].find(
      (button) => button.textContent === 'deleted-data.restore',
    );
    expect(restore).toBeDefined();
    restore!.click();
    await flushPromises();
    expect(api.preview).toHaveBeenCalledWith({
      resource: 'system:user',
      ids: ['42'],
      action: 'restore',
    });
    expect(api.restore).not.toHaveBeenCalled();
    await api.confirm.mock.calls[0]![0].onOk();
    expect(api.restore).toHaveBeenCalledWith({ resource: 'system:user', ids: ['42'] });
    expect(restored).toHaveBeenCalledOnce();
    expect(api.purge).not.toHaveBeenCalled();
  });

  it('discards pending results when view permission is revoked', async () => {
    granted.value = ['system:user:deleted:list'];
    let resolve!: (value: unknown) => void;
    api.list.mockImplementationOnce(
      () =>
        new Promise((done) => {
          resolve = done;
        }),
    );
    const wrapper = createView();
    await showDeleted(wrapper);
    granted.value = [];
    await flushPromises();
    resolve({ items: [{ id: 'private', values: {}, deletedAt: '', deletedBy: '' }], total: 1 });
    await flushPromises();
    expect(Boolean(wrapper.querySelector('.normal-records'))).toBe(true);
    expect(wrapper.textContent).not.toContain('private');
    expect(Boolean(wrapper.querySelector('.records'))).toBe(false);
  });
  it('removes an open drawer immediately when the view grant is revoked', async () => {
    granted.value = ['system:user:deleted:list'];
    api.list.mockResolvedValueOnce({ viewMode: 'right', items: [{ id: 'private' }], total: 1 });
    const wrapper = createView();
    await showDeleted(wrapper);
    expect(wrapper.querySelector('aside')?.textContent).toContain('private');
    granted.value = [];
    await nextTick();
    expect(wrapper.querySelector('aside')).toBeNull();
    expect(wrapper.textContent).not.toContain('private');
    expect(wrapper.querySelector('[aria-label="deleted-data.open"]')).toBeNull();
    expect(restored).not.toHaveBeenCalled();
  });

  it('disables restoration when the historical relationship batch is missing', async () => {
    granted.value = ['system:user:deleted:list', 'system:user:deleted:restore'];
    api.list.mockResolvedValue({
      viewMode: 'inline',
      items: [
        {
          id: 'old',
          values: {},
          deletedAt: '',
          deletedBy: '',
          restoreBlockedReason: 'missingDeletionBatch',
        },
      ],
      total: 1,
    });
    const wrapper = createView();
    await showDeleted(wrapper);
    const restore = [...wrapper.querySelectorAll('button')].find(
      (button) => button.textContent === 'deleted-data.restore',
    )!;
    expect(restore.disabled).toBe(true);
    expect(restore.title).toBe('deleted-data.missingDeletionBatch');
    restore.click();
    await flushPromises();
    expect(api.preview).not.toHaveBeenCalled();
  });

  it('blocks repeated confirmations and rechecks permission before the final action', async () => {
    granted.value = ['system:user:deleted:list', 'system:user:deleted:restore'];
    const wrapper = createView();
    await showDeleted(wrapper);
    const restore = [...wrapper.querySelectorAll('button')].find(
      (button) => button.textContent === 'deleted-data.restore',
    )!;
    restore.click();
    await flushPromises();
    restore.click();
    await flushPromises();
    expect(api.confirm).toHaveBeenCalledOnce();
    granted.value = ['system:user:deleted:list'];
    await flushPromises();
    await api.confirm.mock.calls[0]![0].onOk();
    expect(api.restore).not.toHaveBeenCalled();
  });
});
