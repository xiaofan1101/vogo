import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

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
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('ant-design-vue', () => ({
  message: { success: vi.fn() },
  Modal: { confirm: api.confirm },
}));

import BusinessDataView from '../business-data-view.vue';

const RadioGroup = defineComponent({
  name: 'ARadioGroup',
  props: ['value'],
  emits: ['update:value'],
  setup(_, { emit }) {
    return () =>
      h('div', [
        h('button', { class: 'normal-tab', onClick: () => emit('update:value', false) }, 'normal'),
        h('button', { class: 'deleted-tab', onClick: () => emit('update:value', true) }, 'deleted'),
      ]);
  },
});
const Table = defineComponent({
  name: 'ATable',
  props: ['dataSource', 'rowSelection', 'columns', 'pagination'],
  setup(props, { slots }) {
    return () =>
      h(
        'div',
        { class: 'records' },
        props.dataSource.map((record: { id: string }) =>
          h('div', [
            h('span', { class: 'record-id' }, record.id),
            slots.bodyCell?.({ column: { key: 'action' }, record }),
          ]),
        ),
      );
  },
});
const cleanups: (() => void)[] = [];
const restored = vi.fn();

function createView(overrides: Record<string, unknown> = {}) {
  const element = document.createElement('div');
  document.body.append(element);
  const app = createApp({
    render: () =>
      h(
        BusinessDataView,
        {
          resource: 'system:user',
          fields: [{ key: 'username', title: 'Username' }],
          onRestored: restored,
          ...overrides,
        },
        { default: () => h('div', { class: 'normal-records' }, 'normal') },
      ),
  });
  app.component('ARadioGroup', RadioGroup);
  for (const [name, tag] of [
    ['a-radio-button', 'button'],
    ['a-card', 'div'],
    ['a-space', 'span'],
    ['a-button', 'button'],
  ] as const) {
    app.component(
      name,
      defineComponent({
        setup(_, { slots }) {
          return () => h(tag, slots.default?.());
        },
      }),
    );
  }
  app.component('AInputSearch', {
    render() {
      return h('input');
    },
  });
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
  element.querySelector<HTMLButtonElement>(value ? '.deleted-tab' : '.normal-tab')!.click();
  await flushPromises();
}

beforeEach(() => {
  vi.clearAllMocks();
  granted.value = [];
  api.list.mockResolvedValue({
    items: [{ id: '42', values: { username: 'test' }, deletedAt: '', deletedBy: '' }],
    total: 1,
  });
  api.preview.mockResolvedValue({ records: 1, relatedCount: 2 });
  api.restore.mockResolvedValue(undefined);
});
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
});

describe('business deleted-data view', () => {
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
    expect(Boolean(wrapper.querySelector('.deleted-tab'))).toBe(false);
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
  it('disables restoration when the historical relationship batch is missing', async () => {
    granted.value = ['system:user:deleted:list', 'system:user:deleted:restore'];
    api.list.mockResolvedValue({
      items: [
        {
          id: 'old',
          values: {},
          deletedAt: '',
          deletedBy: '',
          restoreBlockedReason: 'legacyRelations',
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
    expect(restore.title).toBe('deleted-data.legacyRelations');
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
