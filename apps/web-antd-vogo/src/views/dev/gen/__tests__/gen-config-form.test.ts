import type { Slots } from 'vue';

import type { GenApi } from '#/api/dev/gen';

import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { fieldsToMasterColumns, tableColumnToField } from '../modules/field-mapping';
import VisualEditor from '../visual.vue';

const api = vi.hoisted(() => ({
  route: { params: { id: 'gen-1' }, query: {} },
  replace: vi.fn(),
  access: vi.fn(),
  execute: vi.fn(),
  preview: vi.fn(),
  detail: vi.fn(),
  edit: vi.fn(),
  menus: vi.fn(),
  sync: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({
  useRoute: () => api.route,
  useRouter: () => ({ push: vi.fn(), replace: api.replace }),
}));
vi.mock('@vben/stores', async (load) => ({
  ...(await load<typeof import('@vben/stores')>()),
  useTabbarStore: () => ({ $patch: vi.fn() }),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: api.access }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: () => h('i') }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/dev/gen', () => ({
  getGenColumnListApi: vi.fn(),
  getGenTableListApi: vi.fn(),
  createGenCodesApi: api.edit,
  updateGenCodesApi: api.edit,
  executeGenCodeApi: api.execute,
  getGenDetailApi: api.detail,
  getGenSelectsApi: vi.fn(async () => ({
    dictTypes: [],
    formModes: [],
    formRoles: [],
    genTypes: [],
    queryWheres: [],
    refTables: [{ isTree: true, label: 'admin_dept (部门)', value: 'admin_dept' }],
    tableAligns: [],
  })),
  previewGenCodeApi: api.preview,
  syncGenColumnsApi: api.sync,
}));
vi.mock('#/api/system/menu', () => ({ getMenuListApi: api.menus }));
vi.mock('@vben/common-ui', () => ({
  // 图标选择器按 v-model（modelValue）收发图标名；按钮模拟用户选中一个图标。
  IconPicker: defineComponent({
    props: {
      modelValue: { default: '', type: String },
      pageSize: { default: 0, type: Number },
      prefix: { default: '', type: String },
    },
    emits: ['update:modelValue'],
    setup(props, { emit }) {
      return () =>
        h(
          'button',
          {
            'data-test': 'icon-picker',
            onClick: () => emit('update:modelValue', 'lucide:users'),
          },
          props.modelValue,
        );
    },
  }),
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
  const app = createApp(VisualEditor);
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

function parentMenuField(host: HTMLElement) {
  return [...host.querySelectorAll<HTMLElement>('.ant-form-item')].find(
    (item) =>
      item.querySelector('.ant-form-item-label')?.textContent?.trim() === 'dev.texts.parentMenu',
  )!;
}

async function openParentMenu(host: HTMLElement) {
  parentMenuField(host)
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
}

function visibleMenuNodes() {
  // rc-tree 另放一个空的隐藏节点用来量高度，只看有标题的节点。
  return [...document.querySelectorAll<HTMLElement>('.ant-select-tree-treenode')]
    .map((node) => node.textContent?.trim())
    .filter(Boolean);
}

function button(label: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === label,
  )!;
}

async function click(label: string) {
  button(label).click();
  await flush();
}

function save() {
  return click('dev.texts.saveConfigurationOnly');
}

function columns(...names: string[]) {
  return fieldsToMasterColumns(
    names.map((name) =>
      tableColumnToField({
        name,
        comment: name,
        sqlType: 'varchar(60)',
        type: 'varchar',
        index: '',
        goType: 'string',
        tsType: 'string',
        length: 60,
        isNullable: false,
        isPrimary: false,
      }),
    ),
  );
}

async function typeInto(host: HTMLElement, selector: string, value: string) {
  const field = host.querySelector<HTMLInputElement>(selector)!;
  field.value = value;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

function savedColumns() {
  return JSON.parse(api.edit.mock.lastCall![0].masterColumns) as GenApi.MasterColumn[];
}

function savedMenu() {
  const params = api.edit.mock.lastCall![0] as { options: string };
  return (JSON.parse(params.options) as { menu: { icon: string; pid: string } }).menu;
}

beforeEach(() => {
  api.access.mockReturnValue(true);
  api.execute.mockResolvedValue({ files: ['orders.go'] });
  api.detail.mockResolvedValue({
    businessName: 'order',
    createdAt: '',
    dbName: 'default',
    genStatus: 0,
    genTemplate: 0,
    genType: 10,
    id: 'gen-1',
    masterColumns: columns('title', 'code'),
    moduleName: 'shop',
    options: {
      autoOps: [],
      menu: { icon: '', name: 'Orders', pid: '' },
      presetStep: { formGridCols: 2 },
      tree: { pidColumn: '', titleColumn: '' },
    },
    schemaName: 'shared',
    tableComment: 'Orders',
    tableName: 'shop_order',
    varName: 'Order',
  });
  api.menus.mockResolvedValue([
    {
      type: 1,
      children: [{ type: 2, children: [], id: 'menu-users', name: 'Users', title: 'Users' }],
      id: 'menu-system',
      name: 'System',
      title: 'System',
    },
    { type: 2, children: [], id: 'menu-shop', name: 'Shop', title: 'Shop' },
    { type: 3, children: [], id: 'button', name: 'Delete', title: 'Delete' },
  ]);
  api.edit.mockResolvedValue({ id: 'gen-1' });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

describe('saved visual configuration', () => {
  it('left-aligns the basic form labels', async () => {
    const host = await mountPage();

    const labels = [...host.querySelectorAll('[data-field] .ant-form-item-label')];
    expect(labels.length).toBeGreaterThan(0);
    for (const label of labels) {
      expect(label.classList.contains('ant-form-item-label-left')).toBe(true);
    }
  });

  it('defaults the parent menu to the first menu and picks another from a collapsed menu tree', async () => {
    const host = await mountPage();

    expect(parentMenuField(host).querySelector('.ant-select-selection-item')?.textContent).toBe(
      'System',
    );
    await save();
    expect(savedMenu().pid).toBe('menu-system');

    await openParentMenu(host);
    expect(visibleMenuNodes()).toEqual(['System', 'Shop']);

    const search = parentMenuField(host).querySelector<HTMLInputElement>('input')!;
    search.value = 'Users';
    search.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-tree-node-content-wrapper')]
      .find((node) => node.textContent?.trim() === 'Users')!
      .click();
    await flush();

    await save();
    expect(savedMenu().pid).toBe('menu-users');
  });

  it('blocks stale saves while syncing columns and until a failed reload is retried', async () => {
    const sync = Promise.withResolvers<boolean>();
    api.sync.mockReturnValueOnce(sync.promise);
    const host = await mountPage();
    host.querySelector<HTMLElement>('[data-test="icon-picker"]')!.click();
    await flush();
    await click('dev.texts.next');
    button('dev.texts.synchronizeDatabaseFields').click();
    await save();
    expect(api.sync).toHaveBeenCalledExactlyOnceWith('gen-1', false);
    expect(api.edit).not.toHaveBeenCalled();
    api.detail.mockRejectedValueOnce(new Error('reload failed'));
    sync.resolve(true);
    await flush();
    expect(button('dev.texts.saveConfigurationOnly')).toBeUndefined();
    expect(button('dev.texts.generateCode')).toBeUndefined();
    await click('common.refresh');
    await save();
    expect(api.sync).toHaveBeenCalledOnce();
    expect(api.edit).toHaveBeenCalledOnce();
    expect(savedMenu().icon).toBe('lucide:users');
  });

  it('merges edits and dragged order with new server settings and physical columns', async () => {
    const host = await mountPage();
    await typeInto(host, '[data-field="businessName"] input', 'Purchases');
    host.querySelector<HTMLElement>('[data-test="icon-picker"]')!.click();
    await click('dev.texts.next');
    await typeInto(host, '.field-property-panel .ant-input', 'Edited');
    const cards = host.querySelectorAll('.field-card');
    cards[1]!.dispatchEvent(new Event('dragstart', { bubbles: true }));
    cards[0]!.dispatchEvent(new Event('drop', { bubbles: true, cancelable: true }));
    await flush();
    const fresh = columns('title', 'code', 'new_col');
    Object.assign(fresh[0]!, {
      sqlType: 'integer',
      dataType: 'integer',
      formMode: 'InputNumber',
      goType: 'int',
      queryWhere: '=',
    });
    fresh[1]!.width = 156;
    api.detail.mockResolvedValueOnce({ ...(await api.detail()), masterColumns: fresh });
    await click('dev.texts.synchronizeDatabaseFields');
    expect(api.sync).toHaveBeenCalledWith('gen-1', false);
    expect(api.edit).not.toHaveBeenCalled();
    await save();
    expect(savedMenu().icon).toBe('lucide:users');
    expect(api.edit.mock.lastCall![0].businessName).toBe('Purchases');
    expect(savedColumns()).toMatchObject([
      { name: 'code', width: 156 },
      { name: 'title', dc: 'Edited', goType: 'int', queryWhere: '=' },
      { name: 'new_col' },
    ]);
  });

  it('only resets fields after confirmation and keeps the draft menu and business name', async () => {
    const host = await mountPage();
    await typeInto(host, '[data-field="businessName"] input', 'Purchases');
    host.querySelector<HTMLElement>('[data-test="icon-picker"]')!.click();
    await click('dev.texts.next');
    await typeInto(host, '.field-property-panel .ant-input', 'Discarded');
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await click('dev.texts.resetFields');
    expect(api.sync).not.toHaveBeenCalled();
    api.detail.mockResolvedValueOnce({
      ...(await api.detail()),
      masterColumns: columns('code', 'title'),
    });
    await confirm.mock.calls[0]![0].onOk?.();
    await flush();
    expect(api.sync).toHaveBeenCalledExactlyOnceWith('gen-1', true);
    expect(api.edit).not.toHaveBeenCalled();
    await save();
    expect(savedMenu().icon).toBe('lucide:users');
    expect(api.edit.mock.lastCall![0].businessName).toBe('Purchases');
    expect(savedColumns()).toMatchObject([{ name: 'code' }, { name: 'title', dc: 'title' }]);
  });

  it('can execute directly after confirmation without requiring preview permission', async () => {
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    vi.spyOn(Modal, 'success').mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    api.access.mockImplementation((codes: string[]) => !codes.includes('dev:gen:preview'));
    await mountPage();
    await click('dev.texts.next');
    expect(button('dev.texts.previewCode')).toBeUndefined();
    await click('dev.texts.generateCode');
    expect(api.execute).not.toHaveBeenCalled();
    expect(api.edit).not.toHaveBeenCalled();
    await confirm.mock.calls[0]![0].onOk?.();
    expect(api.edit).toHaveBeenCalledOnce();
    expect(api.preview).not.toHaveBeenCalled();
    expect(api.execute).toHaveBeenCalledExactlyOnceWith('gen-1');
  });

  it('does not offer write or synchronization actions to a detail-only user', async () => {
    api.access.mockReturnValue(false);
    await mountPage();
    await click('dev.texts.next');
    for (const key of [
      'saveConfigurationOnly',
      'synchronizeDatabaseFields',
      'resetFields',
      'generateCode',
    ]) {
      expect(button(`dev.texts.${key}`)).toBeUndefined();
    }
  });

  it('does not allow a failed detail load to become an empty new record', async () => {
    api.detail.mockRejectedValueOnce(new Error('load failed'));
    const host = await mountPage();
    expect(host.querySelector('.source-grid')).toBeNull();
    expect(button('dev.texts.saveConfigurationOnly')).toBeUndefined();
    await click('common.refresh');
    await save();
    expect(api.edit.mock.lastCall![0].id).toBe('gen-1');
  });
});
