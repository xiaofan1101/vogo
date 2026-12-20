import type { Slots } from 'vue';

import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import GenConfig from '../config.vue';

const api = vi.hoisted(() => ({
  route: { params: { id: 'gen-1' }, query: {} },
  replace: vi.fn(),
  columns: vi.fn(),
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
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/dev/gen', () => ({
  getGenColumnListApi: api.columns,
  createGenCodesApi: api.edit,
  updateGenCodesApi: api.edit,
  executeGenCodeApi: vi.fn(),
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
  previewGenCodeApi: vi.fn(),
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
  const app = createApp(GenConfig);
  app.use(Antd);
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

async function save() {
  [...document.querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === 'dev.texts.saveConfigurationOnly')!
    .click();
  await flush();
}

function savedMenu() {
  const params = api.edit.mock.lastCall![0] as { options: string };
  return (JSON.parse(params.options) as { menu: { icon: string; pid: string } }).menu;
}

beforeEach(() => {
  api.route.params.id = 'gen-1';
  api.detail.mockResolvedValue({
    businessName: 'order',
    createdAt: '',
    dbName: 'default',
    genStatus: 0,
    genTemplate: 0,
    genType: 10,
    id: 'gen-1',
    masterColumns: [],
    moduleName: 'shop',
    options: {
      autoOps: [],

      menu: { icon: '', name: 'Orders', pid: '' },
      presetStep: { formGridCols: 2 },
      tree: { pidColumn: '', titleColumn: '' },
    },
    schemaName: '',
    tableComment: 'Orders',
    tableName: 'shop_order',
    varName: 'Order',
  });
  api.menus.mockResolvedValue([
    {
      children: [{ children: [], id: 'menu-users', name: 'Users', title: 'Users' }],
      id: 'menu-system',
      name: 'System',
      title: 'System',
    },
    { children: [], id: 'menu-shop', name: 'Shop', title: 'Shop' },
  ]);
  api.edit.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('gen config form', () => {
  it('left-aligns the basic form labels', async () => {
    const host = await mountPage();

    const labels = [...host.querySelectorAll('.ant-tabs-tabpane-active .ant-form-item-label')];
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
    [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab')]
      .find((tab) => tab.textContent?.trim() === 'dev.texts.mainTableFields')!
      .click();
    await flush();
    const button = (label: string) =>
      [...host.querySelectorAll('button')].find((item) => item.textContent?.trim() === label)!;
    button('dev.texts.synchronizeFields').click();
    await save();
    expect(api.sync).toHaveBeenCalledExactlyOnceWith('gen-1', false);
    expect(api.edit).not.toHaveBeenCalled();
    api.detail.mockRejectedValueOnce(new Error('reload failed'));
    sync.resolve(true);
    await flush();
    await save();
    expect(api.edit).not.toHaveBeenCalled();
    button('common.refresh').click();
    await flush();
    await save();
    expect(api.edit).toHaveBeenCalledOnce();
    expect(savedMenu().icon).toBe('lucide:users');
  });

  it('keeps unsaved menu and column edits on sync without writing them automatically', async () => {
    const base = await api.detail();
    const original = {
      id: 1,
      name: 'title',
      dc: 'Original',
      goType: 'string',
      sqlType: 'text',
      queryWhere: 'LIKE %...%',
      isQuery: true,
    };
    api.detail.mockResolvedValueOnce({ ...structuredClone(base), masterColumns: [original] });
    api.detail.mockResolvedValue({
      ...structuredClone(base),
      masterColumns: [
        { ...original, dc: 'Original', goType: 'int', sqlType: 'integer', queryWhere: '=' },
        { id: 2, name: 'new_col', goType: 'int', sqlType: 'integer' },
      ],
    });
    api.sync.mockResolvedValue(true);
    const host = await mountPage();
    host.querySelector<HTMLElement>('[data-test="icon-picker"]')!.click();
    await flush();
    const tab = [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab')].find(
      (item) => item.textContent?.trim() === 'dev.texts.mainTableFields',
    )!;
    tab.click();
    await flush();
    const label = host.querySelector<HTMLInputElement>('.ant-table-row td input.ant-input')!;
    label.value = 'Edited';
    label.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    const button = [...host.querySelectorAll('button')].find(
      (item) => item.textContent?.trim() === 'dev.texts.synchronizeFields',
    )!;
    button.click();
    await flush();
    expect(api.sync).toHaveBeenCalledWith('gen-1', false);
    expect(api.edit).not.toHaveBeenCalled();
    await save();
    expect(savedMenu().icon).toBe('lucide:users');
    expect(JSON.parse(api.edit.mock.lastCall![0].masterColumns)).toMatchObject([
      { name: 'title', dc: 'Edited', goType: 'int', queryWhere: '=' },
      { name: 'new_col' },
    ]);
  });

  it('disables both query controls for JSON columns', async () => {
    api.detail.mockResolvedValue({
      ...(await api.detail()),
      masterColumns: [
        {
          id: 1,
          name: 'metadata',
          goType: '*gjson.Json',
          sqlType: 'jsonb',
          isQuery: false,
          queryWhere: '',
          formGridSpan: 1,
        },
      ],
    });
    const host = await mountPage();
    [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab')]
      .find((tab) => tab.textContent?.trim() === 'dev.texts.mainTableFields')!
      .click();
    await flush();
    const headers = [...host.querySelectorAll('.ant-table-thead th')];
    const cells = host.querySelectorAll('.ant-table-tbody tr.ant-table-row td');
    for (const label of ['dev.texts.search', 'dev.texts.queryCondition']) {
      const index = headers.findIndex((cell) => cell.textContent?.trim() === label);
      expect(cells[index]?.querySelector('input')?.disabled).toBe(true);
    }
  });

  it('does not let the primary key be marked editable', async () => {
    const column = (name: string, isEdit: boolean) => ({
      align: 'left',
      dataType: 'bigint',
      dc: name,
      defaultValue: null,
      dictType: null,
      extra: '',
      formGridSpan: 1,
      formMode: 'InputNumber',
      formRole: 'none',
      goName: name,
      goType: 'int64',
      id: 0,
      index: '',
      isAllowNull: 'NO',
      isEdit,
      isExport: false,
      isList: true,
      isQuery: false,
      isSort: false,
      length: 0,
      name,
      queryWhere: '=',
      required: false,
      sqlType: 'bigint',
      tsName: name,
      tsType: 'string',
      unique: false,
      width: 100,
    });
    api.detail.mockResolvedValue({
      ...(await api.detail()),
      masterColumns: [
        column('id', false),
        column('title', true),
        { ...column('created_by', true), id: 3 },
        { ...column('tenant_id', true), id: 4 },
      ],
    });
    const host = await mountPage();
    [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab')]
      .find((tab) => tab.textContent?.trim() === 'dev.texts.mainTableFields')!
      .click();
    await flush();

    const headers = [...host.querySelectorAll('.ant-table-thead th')];
    const index = headers.findIndex((cell) => cell.textContent?.trim() === 'dev.texts.edit2');
    const editable = [...host.querySelectorAll('.ant-table-tbody tr.ant-table-row')].map(
      (row) => !!row.querySelectorAll('td')[index]?.querySelector('input'),
    );
    expect(editable).toEqual([false, true, false, false]);
  });

  it('lets reference columns pick a referenced table or mark themselves as not a reference', async () => {
    const column = (name: string, goType: string, refTable: string) => ({
      align: 'left',
      dataType: goType === 'int64' ? 'bigint' : 'character varying',
      dc: name,
      defaultValue: null,
      dictType: null,
      extra: '',
      formGridSpan: 1,
      formMode: refTable
        ? 'Reference'
        : ({ int64: 'InputNumber', string: 'Input' } as Record<string, string>)[goType],
      formRole: 'none',
      goName: name,
      goType,
      id: 0,
      index: '',
      isAllowNull: 'NO',
      isEdit: true,
      isExport: false,
      isList: true,
      isQuery: false,
      isSort: false,
      length: 0,
      name,
      queryWhere: '=',
      refTable,
      required: false,
      sqlType: goType === 'int64' ? 'bigint' : 'varchar(64)',
      tsName: name,
      tsType: 'string',
      unique: false,
      width: 100,
    });
    api.detail.mockResolvedValue({
      ...(await api.detail()),
      masterColumns: [
        column('id', 'int64', ''),
        column('dept_id', 'int64', 'admin_dept'),
        column('vendor_id', 'int64', ''),
        column('title', 'string', ''),
        column('tenant_id', 'int64', ''),
      ],
    });
    const host = await mountPage();
    [...host.querySelectorAll<HTMLElement>('.ant-tabs-tab')]
      .find((tab) => tab.textContent?.trim() === 'dev.texts.mainTableFields')!
      .click();
    await flush();

    // 只有 bigint 且名字以 _id 结尾的列（不含主键和租户）有「引用的表」。
    const selects = [...host.querySelectorAll<HTMLElement>('[data-test="ref-table"]')];
    expect(selects).toHaveLength(2);
    expect(selects[0]!.querySelector('.ant-select-selection-item')?.textContent).toBe(
      'admin_dept (部门)',
    );
    expect(selects[1]!.querySelector('.ant-select-selection-item')).toBeNull();

    selects[1]!
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const options = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')];
    expect(options.map((option) => option.textContent?.trim())).toEqual([
      'dev.texts.notAReference',
      'shop_order',
      'admin_dept (部门)',
    ]);
    options[0]!.click();
    await flush();

    await save();
    const params = api.edit.mock.lastCall![0] as { masterColumns: string };
    const saved = JSON.parse(params.masterColumns) as { name: string; refTable: string }[];
    expect(Object.fromEntries(saved.map((item) => [item.name, item.refTable]))).toEqual({
      dept_id: 'admin_dept',
      id: '',
      tenant_id: '',
      title: '',
      vendor_id: '-',
    });
  });

  it('saves the menu icon chosen in the icon picker', async () => {
    const host = await mountPage();

    host.querySelector<HTMLButtonElement>('[data-test="icon-picker"]')!.click();
    await flush();
    expect(host.querySelector('[data-test="icon-picker"]')?.textContent).toBe('lucide:users');

    await save();
    expect(savedMenu().icon).toBe('lucide:users');
  });
});

it('loads editable column settings before creating a configuration and keeps the returned ID', async () => {
  api.route.params.id = 'new';
  api.route.query = {
    tableName: 'shop_order',
    moduleName: 'shop',
    genType: '10',
    businessName: 'Orders',
  };
  api.columns.mockResolvedValue([
    {
      name: 'status',
      sqlType: 'integer',
      type: 'integer',
      isNullable: false,
      hasDefault: false,
      comment: 'Status',
    },
  ]);
  api.edit.mockResolvedValue({ id: 'gen-7' });
  const host = await mountPage();
  expect(api.edit).not.toHaveBeenCalled();
  const entity = host.querySelector<HTMLInputElement>('[data-field="varName"] input')!;
  expect(entity.value).toBe('ShopOrder');
  expect(entity.readOnly).toBe(true);
  await save();
  expect(JSON.parse(api.edit.mock.calls[0]![0].masterColumns)[0]).toMatchObject({
    name: 'status',
    isEdit: true,
    required: true,
  });
  expect(api.replace).toHaveBeenCalledWith('/dev/gen/config/gen-7');
  await save();
  expect(api.edit.mock.calls[1]![0].id).toBe('gen-7');
});
