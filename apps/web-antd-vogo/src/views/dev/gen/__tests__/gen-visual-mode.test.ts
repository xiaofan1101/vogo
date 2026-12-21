import type { Component, Slots } from 'vue';

import type { GenApi } from '#/api/dev/gen';

import { globSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { createApp, defineComponent, h, KeepAlive, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { i18n } from '@vben/locales';
import { useTabbarStore } from '@vben/stores';

import Antd, { Modal } from 'ant-design-vue';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import GenList from '../index.vue';
import FieldConfigTable from '../modules/field-config-table.vue';
import {
  fieldsToMasterColumns,
  masterColumnToField,
  tableColumnToField,
} from '../modules/field-mapping';
import FieldPropertyPanel from '../modules/field-property-panel.vue';
import VisualEditor from '../visual.vue';
import catalog from './control-catalog.json';

function routePath(relativePath: string) {
  return join(process.cwd(), 'apps/web-antd-vogo/src/views/dev/gen/__tests__', relativePath);
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), 'utf8');
}

const api = vi.hoisted(() => ({
  route: {
    params: { id: 'new' },
    path: '/dev/gen/config/new',
    query: {},
  },
  replace: vi.fn(),
  sync: vi.fn(),
  columns: vi.fn(),
  createTable: vi.fn(),
  remove: vi.fn(),
  detail: vi.fn(),
  edit: vi.fn(),
  execute: vi.fn(),
  list: vi.fn(),
  menus: vi.fn(),
  preview: vi.fn(),
  push: vi.fn(),
  selects: vi.fn(),
  tables: vi.fn(),
}));
vi.mock('#/locales', async () => {
  const locales = await import('@vben/locales');
  return { $t: locales.$t };
});
vi.mock('vue-router', async (load) => ({
  ...(await load<typeof import('vue-router')>()),
  useRoute: () => api.route,
  useRouter: () => ({
    push: api.push,
    replace: api.replace,
    resolve: configRouter.resolve.bind(configRouter),
  }),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.extra?.(),
          slots.search?.(),
          slots.batch?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('#/api/dev/gen', () => ({
  createGenTableApi: api.createTable,
  deleteGenCodesApi: api.remove,
  createGenCodesApi: api.edit,
  updateGenCodesApi: api.edit,
  executeGenCodeApi: api.execute,
  getGenCodesListApi: api.list,
  getGenColumnListApi: api.columns,
  getGenDetailApi: api.detail,
  getGenSelectsApi: api.selects,
  getGenTableListApi: api.tables,
  previewGenCodeApi: api.preview,
  syncGenColumnsApi: api.sync,
}));
vi.mock('#/api/system/menu', () => ({ getMenuListApi: api.menus }));
vi.mock('@vben/icons', () => ({
  IconifyIcon: ({ icon }: { icon?: string }) => h('i', { 'data-icon': icon }),
}));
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
            type: 'button',
          },
          props.modelValue,
        );
    },
  }),
}));

const cleanup: (() => void)[] = [];
const initialLocale = i18n.global.locale.value;
// 只为切换语言的用例准备译文，其余键按键名显示，不必为缺译文告警。
i18n.global.missingWarn = false;
i18n.global.fallbackWarn = false;

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mount(component: Component, props: Record<string, unknown> = {}) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(component, props);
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

function texts(root: ParentNode, selector: string) {
  return [...root.querySelectorAll(selector)].map((item) => item.textContent?.trim());
}

async function click(element: Element | null | undefined) {
  if (!element) throw new Error('missing element');
  (element as HTMLElement).click();
  await flush();
}

function buttonIn(root: ParentNode, text: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === text,
  );
}

async function typeInto(input: HTMLInputElement | null, value: string) {
  if (!input) throw new Error('missing input');
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

async function selectTable(host: HTMLElement, name = 'shop_order') {
  host
    .querySelector('.visual-main-select .ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  await click(
    [...document.querySelectorAll('.ant-select-item-option')].find((option) =>
      option.textContent?.trim().startsWith(`${name} (`),
    ),
  );
}

const configRouter = createRouter({
  history: createMemoryHistory(),
  routes: [{ component: VisualEditor, name: 'GenConfig', path: '/dev/gen/config/:id' }],
});

function openConfigTab(fullPath = '/dev/gen/config/new') {
  const route = configRouter.resolve(fullPath);
  return useTabbarStore().addTab({ ...route, name: route.name ?? undefined });
}

// 按地址切换当前路由，和标签页打开的地址一致。
function visit(fullPath: string) {
  const [path = '', search = ''] = fullPath.split('?');
  api.route.path = path;
  api.route.params.id = path.split('/').at(-1) ?? '';
  api.route.query = Object.fromEntries(new URLSearchParams(search));
}

// 切到其他页面时，按缓存设置停用或卸载编辑器。
async function mountSwitchableEditor(keepAlive: boolean) {
  const active = ref(true);
  const Other = defineComponent(() => () => h('div'));
  const content = () => h(active.value ? VisualEditor : Other);
  const host = await mount(
    defineComponent(() => () => (keepAlive ? h(KeepAlive, null, content) : content())),
  );
  async function show(next: boolean) {
    active.value = next;
    await flush();
  }
  return { host, show };
}

async function leaveDuringFirstSave(keepAlive: boolean, action = 'saveConfigurationOnly') {
  const save = Promise.withResolvers<{ id: string }>();
  api.edit.mockReturnValueOnce(save.promise);
  const tab = openConfigTab();
  const { host, show } = await mountSwitchableEditor(keepAlive);
  await selectTable(host);
  const footer = host.querySelector('.visual-footer')!;
  await click(buttonIn(footer, 'dev.texts.next'));
  await click(buttonIn(footer, 'dev.texts.next'));
  await click(buttonIn(footer, `dev.texts.${action}`));
  expect(api.edit).toHaveBeenCalledTimes(1);
  visit('/dev/gen');
  await show(false);
  return { host, save, show, tab };
}

function isShown(element: Element | null) {
  return !!element && (element as HTMLElement).style.display !== 'none';
}

function column(name: string, overrides: Record<string, unknown> = {}) {
  return {
    comment: name,
    goType: 'string',
    index: '',
    isNullable: false,
    isPrimary: false,
    length: 0,
    name,
    sqlType: 'varchar(255)',
    tsType: 'string',
    type: 'varchar',
    ...overrides,
  };
}

function savedConfig() {
  const params = api.edit.mock.lastCall![0] as GenApi.EditParams & {
    masterColumns: string;
  };
  return {
    ...params,
    options: JSON.parse(params.options) as GenApi.GenOptions,
  };
}

beforeEach(() => {
  setActivePinia(createPinia());
  visit('/dev/gen/config/new');
  api.selects.mockResolvedValue({
    dictTypes: [],
    formModes: [],
    formRoles: [],
    genTypes: [{ label: 'CRUD', value: 10 }],
    queryWheres: [],
    refTables: [{ value: 'admin_dept', label: 'Departments', isTree: true }],
    tableAligns: [],
  });
  api.tables.mockResolvedValue([{ tableComment: 'Orders', tableName: 'shop_order' }]);
  api.menus.mockResolvedValue([{ children: [], id: 'menu-shop', name: 'Shop', title: 'Shop' }]);
  api.columns.mockResolvedValue([
    column('id', { goType: 'int64', isPrimary: true, sqlType: 'bigint' }),
    column('title', { comment: 'Title' }),
  ]);
  api.list.mockResolvedValue({ items: [], total: 0 });
  api.edit.mockImplementation(async ({ id }) => ({ id: id ?? 'gen-9' }));
  api.preview.mockResolvedValue({
    files: [{ content: 'package order', name: 'order.go', path: 'internal/order.go' }],
  });
  api.execute.mockResolvedValue({ files: [] });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  i18n.global.locale.value = initialLocale;
  i18n.global.setLocaleMessage('zh-CN', {});
  i18n.global.setLocaleMessage('en-US', {});
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

function formItem(root: ParentNode, key: string) {
  const item = [...root.querySelectorAll('.ant-form-item')].find(
    (element) => element.querySelector('label')?.textContent?.trim() === `dev.texts.${key}`,
  );
  if (!item) throw new Error(`missing form item ${key}`);
  return item;
}

async function choose(root: Element, label: string) {
  root
    .querySelector('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  expect(root.querySelector('input')!.getAttribute('aria-expanded')).toBe('true');
  const option = [
    ...document.querySelectorAll(
      '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option',
    ),
  ].findLast((item) => item.textContent?.trim() === label);
  if (!option) throw new Error(`missing option ${label}`);
  await click(option);
}

// 按后端样本逐项操作真实选择器和属性面板。分组挂载，避免单个用例渲染过大的表格。
const columnTypes: Record<string, string> = {
  InputNumber: 'bigint',
  InputDecimal: 'numeric(19,2)',
  Switch: 'integer',
};
const sampleRoles: Record<string, GenApi.FormRole> = {
  Input: 'email',
  InputNumber: 'num',
  InputDecimal: 'amount',
};
const editorCases = Object.entries(catalog.controls).map(([mode, spec]) => ({
  mode,
  spec,
  sqlType: columnTypes[mode] ?? spec.types[0]!,
}));
editorCases.push(
  { mode: 'Switch', spec: catalog.controls.Switch, sqlType: 'boolean' },
  { mode: 'InputNumber', spec: catalog.controls.InputNumber, sqlType: 'integer' },
);

async function editProperties(root: Element, editor: (typeof editorCases)[number]) {
  const { spec, sqlType } = editor;
  const bounds: Record<string, [string, string]> = {
    bigint: ['9007199254740993', '9007199254740995'],
    'numeric(19,2)': ['-1.25', '12.55'],
  };
  const bool = sqlType === 'boolean';
  const properties: Record<string, [string, boolean | number | string]> = {
    disabled: ['disabled', true],
    fixed: ['fixedColumn', 'right'],
    placeholder: ['placeholder', 'Example'],
    rows: ['rows', 6],
    count: ['starCount', 7],
    limit: ['uploadLimit', 8],
    accept: ['fileType', '.png,image/jpeg'],
    'checked-value': ['onValue', bool ? true : 2],
    'unchecked-value': ['offValue', bool ? false : 0],
    precision: ['decimalPlaces', 2],
    min: ['minimumValue', bounds[sqlType]?.[0] ?? -5],
    max: ['maximumValue', bounds[sqlType]?.[1] ?? 5],
  };
  const expected: GenApi.ControlProps = {};
  for (const key of spec.props) {
    const [label, value] = properties[key]!;
    const item = formItem(root, label);
    expected[key] = value;
    const readonly = key === 'precision' || (bool && key.endsWith('-value'));
    expect(!!item.querySelector('.ant-form-item-required')).toBe(key.endsWith('-value') && !bool);
    expect(item.querySelector<HTMLInputElement>('input.ant-input[readonly]')?.value).toBe(
      readonly ? String(value) : undefined,
    );
    if (key === 'fixed') await choose(item, 'dev.texts.right');
    else if (key === 'disabled') await click(item.querySelector('.ant-switch'));
    else if (!readonly) await typeInto(item.querySelector('input'), String(value));
  }
  return expected;
}

async function configurePage(columns: GenApi.ColumnItem[], grid?: string) {
  const roles = ['none', 'phone', 'email', 'ip', 'idCard', 'num', 'amount'];
  api.selects.mockResolvedValue({
    ...(await api.selects()),
    genTypes: [
      { label: 'CRUD', value: 10 },
      { label: 'Tree', value: 11 },
    ],
    formRoles: roles.map((value) => ({ label: value, value })),
    tableAligns: [{ label: 'Right', value: 'right' }],
    dictTypes: [{ value: 'sys_common_status', label: 'Status' }],
  });
  api.columns.mockResolvedValue(columns);
  const host = await mount(VisualEditor);
  await selectTable(host);
  await click(buttonIn(host, 'dev.texts.next'));
  if (grid) await choose(formItem(host, 'formGrid'), grid);
  const tree = columns.some((item) => item.name === 'pid');
  if (tree) await choose(formItem(host, 'generationType'), 'Tree');
  const required = new Set(
    [...host.querySelectorAll('.ant-form-item-required')].map((label) => label.textContent),
  );
  expect(required.has('dev.texts.parentId')).toBe(tree);
  expect(required.has('dev.texts.treeTitleField')).toBe(tree);
  await click(buttonIn(host, 'dev.texts.next'));
  const save = () => click(buttonIn(host, 'dev.texts.saveConfigurationOnly'));
  const field = (key: string) => formItem(host.querySelector('.field-property-panel')!, key);
  return { host, field, save };
}

describe('visual control settings', () => {
  const groups = Array.from({ length: Math.ceil(editorCases.length / 6) }, (_, index) => ({
    editors: editorCases.slice(index * 6, index * 6 + 6),
    index,
  }));
  it.each(groups)('saves all control-specific properties for group $index', async ({ editors }) => {
    const source = editors.map(({ mode, sqlType }, i) =>
      column(mode === 'PidTreeSelect' ? 'pid' : `value_${i}`, { sqlType, type: sqlType }),
    );
    source.push(column('title'));
    const { host, field, save } = await configurePage(source);
    const expected = [];
    for (const [i, editor] of editors.entries()) {
      await click(host.querySelectorAll('.field-card')[i]);
      const { mode, spec } = editor;
      await choose(field('designType'), mode);
      const values: Partial<GenApi.MasterColumn> = { formMode: mode, name: source[i]!.name };
      if (spec.source === 'dict') {
        await choose(field('bindDictionary'), 'Status');
        values.dictType = 'sys_common_status';
      } else if (['reference', 'tree'].includes(spec.source)) {
        await choose(field('referenceTable'), 'Departments');
        values.refTable = 'admin_dept';
      } else if (spec.source === 'parent') values.refTable = 'shop_order';
      else if (spec.source === 'attachment') values.refTable = 'sys_attachment';
      if (sampleRoles[mode]) {
        values.formRole = sampleRoles[mode];
        await choose(field('validationRule'), values.formRole);
      }
      const root = [...host.querySelectorAll('.control-properties')].at(-1)!;
      values.props = await editProperties(root, editor);
      expected.push(values);
    }
    await save();
    expect(api.edit).toHaveBeenCalledOnce();
    const saved = savedConfig();
    const tree = source.some(({ name }) => name === 'pid');
    expect(saved.options.tree.pidColumn).toBe(tree ? 'pid' : '');
    expect(!!saved.options.tree.titleColumn).toBe(tree);
    expect(JSON.parse(saved.masterColumns).slice(0, editors.length)).toMatchObject(expected);
    expect(saved.options.visualFields).toEqual(source.map((item) => item.name));
  });

  it('persists the grid, alignment, uniqueness, list and export settings independently', async () => {
    const { host, field, save } = await configurePage(
      [column('code'), column('title')],
      'dev.texts.fourColumnsPerRow',
    );
    const toggle = async (key: string, value: boolean) => {
      await click(field(key).querySelectorAll('.ant-segmented-item-input')[value ? 0 : 1]);
    };
    await choose(field('gridWidth'), '4');
    await choose(field('alignment'), 'Right');
    await typeInto(field('columnWidth').querySelector('input'), '160');
    await toggle('unique', true);
    await toggle('list', false);
    await choose(field('validationRule'), 'email');
    await toggle('edit2', false);
    expect(field('validationRule').querySelector('input')!.disabled).toBe(true);
    await toggle('edit2', true);
    await click(host.querySelectorAll('.field-card')[1]);
    await toggle('export', false);
    await save();
    expect(savedConfig().options.presetStep.formGridCols).toBe(4);
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      {
        align: 'right',
        width: 160,
        unique: true,
        isList: false,
        isExport: true,
        isEdit: true,
        formRole: 'none',
        formGridSpan: 4,
      },
      { isExport: false, isList: true, unique: false, formGridSpan: 1 },
    ]);
  });

  it('blocks saving until dictionary, reference and integer switch values are configured', async () => {
    const { host, field, save } = await configurePage([
      column('code'),
      column('vendor_id', { sqlType: 'bigint' }),
      column('enabled', { sqlType: 'integer' }),
    ]);
    await choose(field('designType'), 'Radio');
    await click(host.querySelectorAll('.field-card')[2]);
    await save();
    expect(api.edit).not.toHaveBeenCalled();
    await choose(field('bindDictionary'), 'Status');
    await save();
    expect(api.edit).not.toHaveBeenCalled();
    await choose(field('referenceTable'), 'Departments');
    await click(host.querySelectorAll('.field-card')[2]);
    await choose(field('designType'), 'Switch');
    await save();
    expect(api.edit).not.toHaveBeenCalled();
    const root = document.querySelector('.control-properties')!;
    await typeInto(formItem(root, 'onValue').querySelector('input'), '2');
    await save();
    expect(api.edit).not.toHaveBeenCalled();
    await typeInto(formItem(root, 'offValue').querySelector('input'), '0');
    await save();
    expect(api.edit).toHaveBeenCalledOnce();
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      { formMode: 'Radio', dictType: 'sys_common_status' },
      { formMode: 'Reference', refTable: 'admin_dept' },
      { formMode: 'Switch', props: { 'checked-value': 2, 'unchecked-value': 0 } },
    ]);
  });
});

describe('visual code generator mode', () => {
  it('keeps server managed columns out of edits and binds query operators to the SQL type', async () => {
    const audit = [
      'tenant_id',
      'created_by',
      'updated_by',
      'deleted_by',
      'created_at',
      'updated_at',
      'deleted_at',
      'delete_batch_id',
    ];
    api.columns.mockResolvedValue([
      column('birthday', { goType: '*gtime.Time', type: 'date', sqlType: 'date' }),
      ...audit.map((name) => column(name)),
    ]);
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    host
      .querySelector('.field-property-panel .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const modes = [...document.querySelectorAll('.ant-select-dropdown')].find((menu) =>
      menu.textContent?.includes('Date'),
    )!;
    expect(texts(modes, '.ant-select-item-option')).toEqual(['Date']);
    await click(modes.querySelector('.ant-select-item-option'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    const columns = JSON.parse(savedConfig().masterColumns) as GenApi.MasterColumn[];
    expect(columns[0]).toMatchObject({
      name: 'birthday',
      formMode: 'Date',
      isQuery: true,
      queryWhere: 'BETWEEN',
      goType: '*gtime.Time',
      sqlType: 'date',
    });
    expect(columns.filter((c) => c.isEdit).map((c) => c.name)).toEqual(['birthday']);
  });

  it('uses equality for a saved blank text query and contains for a new one', () => {
    const title = tableColumnToField(column('title'));
    const [saved] = fieldsToMasterColumns([title]);
    const existing = masterColumnToField({ ...saved!, queryWhere: '' });
    expect(fieldsToMasterColumns([existing])[0]?.queryWhere).toBe('=');
    expect(saved?.queryWhere).toBe('LIKE %...%');
  });

  it('does not let presets, copying or a conflicting name create fictitious columns', async () => {
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(host, 'dev.texts.sortOrder'));
    await click(buttonIn(host.querySelector('.field-card')!, 'dev.texts.copy'));
    expect(host.querySelectorAll('.field-card')).toHaveLength(2);
    const name = [...host.querySelectorAll('.field-property-panel .ant-form-item')]
      .find((item) => item.querySelector('label')?.textContent === 'dev.texts.fieldName')!
      .querySelector('input')!;
    expect(name.readOnly).toBe(true);
    await click(buttonIn(host, 'dev.texts.synchronizeDatabaseFields'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      { name: 'id', dc: 'id' },
      { name: 'title', dc: 'Title' },
    ]);
  });

  it('copies display settings only to an unused, compatible physical column', async () => {
    api.columns.mockResolvedValue([
      column('title', { comment: 'Title' }),
      column('title_3', { comment: 'Subtitle' }),
    ]);
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    const cards = () => host.querySelectorAll('.field-card');
    await click(buttonIn(cards()[1]!, 'dev.texts.delete'));
    expect(cards()).toHaveLength(1);
    await click(buttonIn(cards()[0]!, 'dev.texts.copy'));
    expect(cards()).toHaveLength(2);
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      { name: 'title', dc: 'Title' },
      { name: 'title_3', dc: 'Subtitle' },
    ]);
  });

  it('lets a visual reference column opt out of inference, including after field sync', async () => {
    api.columns.mockResolvedValue([
      column('external_catalog_id', { goType: 'int64', sqlType: 'bigint', type: 'bigint' }),
    ]);
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(host, 'dev.texts.synchronizeDatabaseFields'));
    host
      .querySelector('[data-test="ref-table"] .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const choices = [...document.querySelectorAll('.ant-select-item-option')];
    expect(choices.some((item) => item.textContent?.trim() === 'shop_order')).toBe(true);
    await click(choices.find((item) => item.textContent?.trim() === 'dev.texts.notAReference'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      { name: 'external_catalog_id', refTable: '-' },
    ]);
  });

  it('opens new and existing visual configurations from the list and shows the table description and status', async () => {
    api.list.mockResolvedValue({
      items: [
        {
          genStatus: 1,
          genType: 10,
          id: 'gen-9',
          tableName: 'shop_order',
          tableComment: 'Order details',
          varName: 'Order',
        },
      ],
      total: 1,
    });
    const host = await mount(GenList);
    expect(host.querySelector('.ant-table-tbody')?.textContent).toContain('Order details');
    expect(host.querySelector('.ant-table-tbody')?.textContent).toContain('dev.texts.generated');
    await click(buttonIn(host, 'common.create'));
    expect(api.push).toHaveBeenCalledWith('/dev/gen/config/new');
    await click(buttonIn(host, 'dev.texts.generationConfiguration'));
    expect(api.push).toHaveBeenCalledWith('/dev/gen/config/gen-9');
    const fullPath = '/dev/gen/config/gen-9?pageKey=/dev/gen/config/new';
    openConfigTab(fullPath);
    await click(buttonIn(host, 'dev.texts.generationConfiguration'));
    expect(api.push).toHaveBeenLastCalledWith(fullPath);
    expect(api.edit).not.toHaveBeenCalled();
  });

  it('saves a draft without generating, then updates the returned ID and locks the table', async () => {
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    expect(api.edit).not.toHaveBeenCalled();
    await typeInto(formItem(host, 'fieldDescription2').querySelector('input'), 'Order ID');
    await click(buttonIn(footer, 'dev.texts.saveConfigurationOnly'));
    expect(savedConfig()).not.toHaveProperty('id');
    expect(JSON.parse(savedConfig().masterColumns)[0].dc).toBe('Order ID');
    expect(api.replace).toHaveBeenCalledWith(
      expect.objectContaining({ path: '/dev/gen/config/gen-9' }),
    );
    await click(buttonIn(footer, 'dev.texts.previous'));
    expect(buttonIn(footer, 'dev.texts.previous')?.disabled).toBe(true);
    await click(buttonIn(footer, 'dev.texts.saveConfigurationOnly'));
    expect(savedConfig().id).toBe('gen-9');
    expect(api.preview).not.toHaveBeenCalled();
    expect(api.execute).not.toHaveBeenCalled();
  });

  it.each([
    { keepAlive: false, position: 'active' },
    { keepAlive: false, position: 'background' },
    { keepAlive: true, position: 'active' },
    { keepAlive: true, position: 'background' },
  ])(
    'ignores the first save from a closed tab after reopening in the $position tab (keepAlive=$keepAlive)',
    async ({ keepAlive, position }) => {
      const { host, save, show, tab } = await leaveDuringFirstSave(keepAlive, 'previewCode');
      const tabbar = useTabbarStore();
      await tabbar.closeTab(tab, configRouter);
      const fresh = openConfigTab();
      visit(fresh.fullPath);
      await show(true);
      expect(isShown(host.querySelector('.visual-step-content--compact'))).toBe(true);
      expect(buttonIn(host.querySelector('.visual-footer')!, 'dev.texts.next')?.disabled).toBe(
        false,
      );
      if (position === 'background') {
        visit('/system/user');
        await show(false);
      }

      save.resolve({ id: 'old-91' });
      await flush();
      expect(api.replace).not.toHaveBeenCalled();
      expect(tabbar.getTabs).toMatchObject([
        {
          fullPath: '/dev/gen/config/new',
          params: { id: 'new' },
          path: '/dev/gen/config/new',
          query: {},
        },
      ]);
      expect(api.preview).not.toHaveBeenCalled();
      if (position === 'background') {
        visit(openConfigTab().fullPath);
        await show(true);
      }
      await selectTable(host);
      const footer = host.querySelector('.visual-footer')!;
      await click(buttonIn(footer, 'dev.texts.next'));
      await click(buttonIn(footer, 'dev.texts.saveConfigurationOnly'));
      expect(savedConfig()).not.toHaveProperty('id');
      expect(api.replace).toHaveBeenCalledExactlyOnceWith({
        path: '/dev/gen/config/gen-9',
        query: { pageKey: fresh.key },
      });
    },
  );

  it('updates the still-open tab after the uncached editor unmounts', async () => {
    const { save } = await leaveDuringFirstSave(false);
    save.resolve({ id: 'gen-9' });
    await flush();
    expect(api.replace).not.toHaveBeenCalled();
    expect(useTabbarStore().getTabs[0]).toMatchObject({
      path: '/dev/gen/config/gen-9',
      params: { id: 'gen-9' },
      query: { pageKey: '/dev/gen/config/new' },
    });
  });

  it('keeps the first save when returning to the same tab before the response', async () => {
    const { save, show } = await leaveDuringFirstSave(true);
    visit(openConfigTab().fullPath);
    await show(true);
    save.resolve({ id: 'gen-9' });
    await flush();
    expect(api.replace).toHaveBeenCalledExactlyOnceWith({
      path: '/dev/gen/config/gen-9',
      query: { pageKey: '/dev/gen/config/new' },
    });
  });

  it('keeps a configuration first saved while another tab is open when its tab is reopened', async () => {
    const { host, save, show } = await leaveDuringFirstSave(true);
    save.resolve({ id: 'gen-9' });
    await flush();
    expect(api.replace).not.toHaveBeenCalled();
    const [tab] = useTabbarStore().getTabs;
    expect(tab).toMatchObject({
      key: '/dev/gen/config/new',
      params: { id: 'gen-9' },
      path: '/dev/gen/config/gen-9',
    });
    visit(tab!.fullPath);
    await show(true);
    expect(host.querySelector('.visual-step-content--compact')).toBeNull();
    expect(texts(host, '.ant-steps-item-title')).toEqual([
      'dev.texts.basicConfiguration',
      'dev.texts.fieldConfiguration',
      'dev.texts.previewAndGenerate',
    ]);
    await click(buttonIn(host.querySelector('.visual-footer')!, 'dev.texts.saveConfigurationOnly'));
    expect(savedConfig()).toMatchObject({ id: 'gen-9', tableName: 'shop_order' });
  });

  it('drops a late preview after the saved tab is reused for a new configuration', async () => {
    const preview = Promise.withResolvers<{ files: GenApi.PreviewFile[] }>();
    api.preview.mockReturnValueOnce(preview.promise);
    const { host, show } = await mountSwitchableEditor(true);
    const footer = () => host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer(), 'dev.texts.next'));
    await click(buttonIn(footer(), 'dev.texts.next'));
    await click(buttonIn(footer(), 'dev.texts.saveConfigurationOnly'));
    visit('/dev/gen/config/gen-9?pageKey=/dev/gen/config/new');
    await click(buttonIn(footer(), 'dev.texts.previewCode'));
    expect(api.preview).toHaveBeenCalledExactlyOnceWith('gen-9');
    visit('/dev/gen');
    await show(false);
    visit('/dev/gen/config/new');
    await show(true);
    expect(isShown(host.querySelector('.visual-step-content--compact'))).toBe(true);
    preview.resolve({
      files: [{ content: 'package order', name: 'order.go', path: 'internal/order.go' }],
    });
    await flush();
    expect(isShown(host.querySelector('.visual-step-content--compact'))).toBe(true);
    expect(host.querySelector('.preview-panel__path')).toBeNull();
    expect(buttonIn(footer(), 'dev.texts.next')?.disabled).toBe(false);
  });

  it('walks from an existing table through basic and field configuration to generated code', async () => {
    const writeText = vi.fn(async () => {});
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    const host = await mount(VisualEditor);

    expect(texts(host, '.ant-steps-item-title')).toEqual([
      'dev.texts.dataSource',
      'dev.texts.basicConfiguration',
      'dev.texts.fieldConfiguration',
      'dev.texts.previewAndGenerate',
    ]);
    expect(texts(host, '.source-card .source-card__title')).toEqual([
      'dev.texts.selectAnExistingTable2',
      'dev.texts.createANewTable',
    ]);
    // 第一步用收窄的版式：来源卡片和选表下拉框不铺满整页（宽度见下面的样式检查）。
    const sourceStep = host.querySelector('.visual-shell .visual-step-content--compact');
    expect(isShown(sourceStep)).toBe(true);
    await selectTable(host);
    expect(api.columns).toHaveBeenCalledWith('shop_order', 'shared');

    const footer = host.querySelector('.visual-shell .visual-footer')!;
    await click(buttonIn(footer, 'dev.texts.next'));
    expect(isShown(sourceStep)).toBe(false);
    const entityName = host.querySelector<HTMLInputElement>('[data-field="varName"] input');
    expect(entityName?.value).toBe('ShopOrder');
    await click(host.querySelector('[data-test="icon-picker"]'));

    await click(buttonIn(footer, 'dev.texts.next'));
    expect(texts(host, '.field-config-table > .ant-card > .ant-card-head')).toEqual([
      'dev.texts.fieldLibrary',
      expect.stringContaining('dev.texts.fieldList'),
      'dev.texts.propertyConfiguration',
    ]);
    expect(texts(host, '.field-card .field-card__meta')).toEqual([
      'id · bigint · int64 / string',
      'title · varchar(255) · string / string',
    ]);

    await click(buttonIn(footer, 'dev.texts.previewCode'));
    const saved = savedConfig();
    expect(saved).toMatchObject({ tableName: 'shop_order' });
    expect(saved).not.toHaveProperty('varName');
    expect(saved.options.menu.icon).toBe('lucide:users');
    // 未设置宽度的主键应由服务端生成器按 ID 推断。
    expect(JSON.parse(saved.masterColumns)).toContainEqual(
      expect.objectContaining({ name: 'id', width: 0 }),
    );
    expect(api.preview).toHaveBeenCalledWith('gen-9');
    const previewPanel = host.querySelector('.preview-panel')!;
    expect(previewPanel.querySelector('.preview-panel__path')?.textContent).toContain(
      'internal/order.go',
    );
    expect(previewPanel.querySelector('.preview-panel__code')?.textContent).toBe('package order');

    await click(buttonIn(previewPanel, 'dev.texts.copy'));
    expect(writeText).toHaveBeenCalledWith('package order');

    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    const success = vi
      .spyOn(Modal, 'success')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    api.execute.mockResolvedValue({ files: ['order.go', 'index.vue'] });
    await click(buttonIn(footer, 'dev.texts.generateCode'));
    expect(api.execute).not.toHaveBeenCalled();
    await confirm.mock.calls[0]![0].onOk?.();
    expect(api.execute).toHaveBeenCalledWith('gen-9');
    expect(success).toHaveBeenCalledOnce();
  });

  it('keeps the same configuration throughout save, preview and execution', async () => {
    const save = Promise.withResolvers<{ id: string }>();
    const preview = Promise.withResolvers<{ files: [] }>();
    const execute = Promise.withResolvers<{ files: [] }>();
    api.edit.mockReturnValueOnce(save.promise);
    api.preview.mockReturnValueOnce(preview.promise);
    api.execute.mockReturnValueOnce(execute.promise);
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    const previous = buttonIn(footer, 'dev.texts.previous')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    const start = buttonIn(footer, 'dev.texts.previewCode')!;
    start.click();
    start.click();
    await flush();
    expect(api.edit).toHaveBeenCalledTimes(1);
    expect(previous.disabled).toBe(true);
    save.resolve({ id: 'gen-9' });
    await flush();
    expect(api.preview).toHaveBeenCalledExactlyOnceWith('gen-9');
    expect(previous.disabled).toBe(true);
    preview.resolve({ files: [] });
    await flush();
    expect(previous.disabled).toBe(false);
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await click(buttonIn(footer, 'dev.texts.generateCode'));
    void confirm.mock.calls[0]![0].onOk?.();
    await flush();
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(previous.disabled).toBe(true);
    expect(api.edit).toHaveBeenCalledTimes(2);
    expect(savedConfig()).toMatchObject({ id: 'gen-9', tableName: 'shop_order' });
    expect(api.execute).toHaveBeenCalledExactlyOnceWith('gen-9');
    execute.resolve({ files: [] });
    await flush();
    expect(previous.disabled).toBe(false);
  });

  it('only imports columns for the latest selected table', async () => {
    const first = Promise.withResolvers<GenApi.ColumnItem[]>();
    api.tables.mockResolvedValue([
      { tableComment: 'Orders', tableName: 'shop_order' },
      { tableComment: 'Stores', tableName: 'shop_store' },
    ]);
    api.columns.mockReturnValueOnce(first.promise).mockResolvedValueOnce([column('store_name')]);
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    expect(isShown(host.querySelector('.visual-step-content--compact'))).toBe(true);
    await selectTable(host, 'shop_store');
    first.resolve([column('order_no')]);
    await flush();
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    const saved = savedConfig();
    expect(saved.tableName).toBe('shop_store');
    expect(JSON.parse(saved.masterColumns)).toMatchObject([{ name: 'store_name' }]);
  });

  it('keeps tree options empty for CRUD tables', async () => {
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    expect(host.textContent).not.toContain('dev.texts.treeTitleField');
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(savedConfig().options.tree).toEqual({ pidColumn: '', titleColumn: '' });
  });

  it('syncs schema changes without resetting matching fields in a saved configuration', async () => {
    const [removed, status] = fieldsToMasterColumns([
      tableColumnToField(column('removed')),
      tableColumnToField(column('status')),
    ]);
    const saved = {
      ...status,
      dc: 'Order status',
      props: { fixed: 'right' },
      dictType: 'sys_common_status',
      formGridSpan: 2,
      formMode: 'Select',
      isExport: false,
      isSort: true,
      queryWhere: 'IN',
    };
    api.route.params.id = 'gen-3';
    api.detail.mockResolvedValue({
      id: 'gen-3',
      businessName: 'Orders',
      genType: 10,
      moduleName: 'shop',
      schemaName: 'shared',
      tableName: 'shop_order',
      varName: 'Order',
      masterColumns: [removed, saved],
      options: {
        autoOps: [],

        menu: { name: 'Orders', icon: '', pid: 'menu-shop' },
        presetStep: { formGridCols: 2 },
        tree: { pidColumn: '', titleColumn: '' },
        visualFields: ['removed', 'status'],
      },
    });
    const host = await mount(VisualEditor);
    const changed = structuredClone(await api.detail());
    changed.masterColumns = [
      { ...saved, sqlType: 'varchar(80)', length: 80, isAllowNull: 'YES' },
      { ...tableColumnToField(column('added')), id: 3 },
    ];
    changed.options.visualFields = ['status', 'added'];
    api.detail.mockResolvedValue(changed);
    const footer = host.querySelector('.visual-footer')!;
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(host, 'dev.texts.synchronizeDatabaseFields'));
    expect(api.sync).toHaveBeenCalledWith('gen-3', false);
    await click(buttonIn(host, 'dev.texts.previewCode'));
    const params = savedConfig();
    expect(params.id).toBe('gen-3');
    const columns = JSON.parse(params.masterColumns) as GenApi.MasterColumn[];
    expect(columns).toMatchObject([
      { ...saved, sqlType: 'varchar(80)', length: 80, isAllowNull: 'YES' },
      { name: 'added' },
    ]);
    expect(columns[1]!.id).not.toBe(columns[0]!.id);
    expect(params.options.visualFields).toEqual(['status', 'added']);
    expect(columns[0]?.props.fixed).toBe('right');
  });

  it('keeps dragged order and adjusts incompatible queries while syncing schema changes', async () => {
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    const cards = host.querySelectorAll('.field-card');
    cards[1]!.dispatchEvent(new Event('dragstart', { bubbles: true }));
    cards[0]!.dispatchEvent(new Event('drop', { bubbles: true, cancelable: true }));
    await flush();
    expect(host.querySelector('.field-card__meta')?.textContent).toContain('title');
    api.columns.mockResolvedValue([
      column('id', { goType: 'int64', isPrimary: true, sqlType: 'bigint' }),
      column('amount', { goType: 'string', type: 'numeric', sqlType: 'numeric(12,2)' }),
      column('title', { goType: 'int', type: 'integer', sqlType: 'integer' }),
      column('metadata', { goType: '*gjson.Json', type: 'jsonb', sqlType: 'jsonb' }),
    ]);
    await click(buttonIn(host, 'dev.texts.synchronizeDatabaseFields'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      { name: 'title', isQuery: true, queryWhere: '=', goType: 'int' },
      { name: 'id', isQuery: false },
      { name: 'amount', isQuery: true, queryWhere: '=' },
      { name: 'metadata', isQuery: false, queryWhere: '' },
    ]);
  });

  it('does not offer search for JSON and only offers range queries for dates', async () => {
    api.columns.mockResolvedValue([
      column('metadata', { goType: '*gjson.Json', type: 'jsonb', sqlType: 'jsonb' }),
      column('birthday', { goType: '*gtime.Time', type: 'date', sqlType: 'date' }),
    ]);
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    const queryField = (label: string) =>
      [...host.querySelectorAll('.field-property-panel .ant-form-item')].find(
        (item) => item.querySelector('label')?.textContent === label,
      )!;
    expect(queryField('dev.texts.search').querySelector('input')?.disabled).toBe(true);
    await click(host.querySelectorAll('.field-card')[1]);
    queryField('dev.texts.queryOperator')
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const dropdown = [...document.querySelectorAll('.ant-select-dropdown')].find((menu) =>
      menu.textContent?.includes('dev.texts.range'),
    )!;
    expect(texts(dropdown, '.ant-select-item-option')).toEqual(['dev.texts.range']);
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([
      { name: 'metadata', isQuery: false, queryWhere: '' },
      { name: 'birthday', isQuery: true, queryWhere: 'BETWEEN' },
    ]);
  });

  it('does not preview stale fields while synchronizing columns', async () => {
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.next'));
    const pending = Promise.withResolvers<GenApi.ColumnItem[]>();
    api.columns.mockReturnValueOnce(pending.promise);
    await click(buttonIn(host, 'dev.texts.synchronizeDatabaseFields'));
    expect(buttonIn(footer, 'dev.texts.previous')?.disabled).toBe(true);
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(api.edit).not.toHaveBeenCalled();
    pending.resolve([column('new_title')]);
    await flush();
    await click(buttonIn(footer, 'dev.texts.previewCode'));
    expect(JSON.parse(savedConfig().masterColumns)).toMatchObject([{ name: 'new_title' }]);
  });

  it('does not reuse the last table after an import fails', async () => {
    api.tables.mockResolvedValue([
      { tableComment: 'Orders', tableName: 'shop_order' },
      { tableComment: 'Stores', tableName: 'shop_store' },
    ]);
    api.columns
      .mockResolvedValueOnce([column('order_no')])
      .mockRejectedValueOnce(new Error('failed'));
    const host = await mount(VisualEditor);
    const footer = host.querySelector('.visual-footer')!;
    await selectTable(host);
    await selectTable(host, 'shop_store');
    await click(buttonIn(footer, 'dev.texts.next'));
    expect(isShown(host.querySelector('.visual-step-content--compact'))).toBe(true);
    expect(texts(host, '.field-card .field-card__meta')).toEqual([]);
    await selectTable(host, 'shop_store');
    await click(buttonIn(footer, 'dev.texts.next'));
    expect(isShown(host.querySelector('.visual-step-content--compact'))).toBe(false);
  });

  it('deletes the selected configuration records in one request and clears the selection', async () => {
    const closeTab = vi.spyOn(useTabbarStore(), 'closeTab').mockResolvedValue();
    const openOrder = openConfigTab('/dev/gen/config/gen-2?pageKey=/dev/gen/config/new');
    openConfigTab('/dev/gen/config/new?pageKey=other');
    api.list.mockResolvedValueOnce({
      items: [
        { id: 'gen-1', varName: 'Coupon' },
        { id: 'gen-2', varName: 'Order' },
      ],
      total: 2,
    });
    const host = await mount(GenList);
    await click(host.querySelector('.ant-table-thead .ant-checkbox-input'));
    await click(buttonIn(host, 'operations.common.batchDelete'));
    await click(document.querySelector('.ant-popover .ant-btn-primary'));
    expect(api.remove).toHaveBeenCalledExactlyOnceWith(['gen-1', 'gen-2']);
    expect(closeTab).toHaveBeenCalledExactlyOnceWith(openOrder, expect.anything());
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(buttonIn(host, 'operations.common.batchDelete')?.disabled).toBe(true);
  });

  it('pages past the first 100 history entries, searches on the server and ignores stale pages', async () => {
    const item = { id: 'gen-1', tableName: 'shop_coupon', varName: 'Coupon' };
    const stale = Promise.withResolvers<{ items: unknown[]; total: number }>();
    api.list
      .mockResolvedValueOnce({ items: [{ id: 'gen-106', varName: 'Order' }], total: 106 })
      .mockReturnValueOnce(stale.promise)
      .mockResolvedValueOnce({ items: [item], total: 1 });
    const history = await mount(GenList);
    await click(history.querySelector('.ant-pagination-item-11 a'));
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 11, pageSize: 10 }));
    await typeInto(history.querySelector('[data-field="varName"] input'), '  Coupon  ');
    history.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 1, pageSize: 10, varName: 'Coupon' }),
    );
    expect(history.querySelector('.ant-table-tbody')?.textContent).toContain('shop_coupon');
    stale.resolve({ items: [{ id: 'gen-2', varName: 'Stale' }], total: 106 });
    await flush();
    expect(history.querySelector('.ant-table-tbody')?.textContent).toContain('shop_coupon');
    expect(history.querySelector('.ant-pagination-item-active')?.textContent).toBe('1');
  });

  it('reloads the last remaining history page after deleting the only entry on a later page', async () => {
    const item = { id: 'gen-1', varName: 'Coupon', tableName: 'shop_coupon' };
    const closeTab = vi.spyOn(useTabbarStore(), 'closeTab').mockResolvedValue();
    const openCoupon = openConfigTab('/dev/gen/config/gen-1');
    api.list.mockImplementation(async ({ page }) => {
      const deleted = api.remove.mock.calls.length > 0;
      const lastPage = deleted ? [] : [item];
      const items = page === 1 ? [{ id: 'gen-7', varName: 'Order' }] : lastPage;
      return { items, total: deleted ? 10 : 11 };
    });
    const history = await mount(GenList);
    await click(history.querySelector('.ant-pagination-item-2 a'));
    const confirm = vi
      .spyOn(Modal, 'confirm')
      .mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await click(buttonIn(history, 'dev.texts.delete'));
    expect(closeTab).not.toHaveBeenCalled();
    await confirm.mock.calls[0]![0].onOk?.();
    await flush();
    expect(api.remove).toHaveBeenCalledWith(['gen-1']);
    expect(closeTab).toHaveBeenCalledExactlyOnceWith(openCoupon, expect.anything());
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1 }));
    expect(history.querySelector('.ant-table-tbody')?.textContent).toContain('Order');
  });

  it('preserves saved column settings and visual properties when previewing history', async () => {
    const savedColumn = (name: string, refTable: string): GenApi.MasterColumn => ({
      align: 'left',
      dataType: 'bigint',
      dc: name,
      defaultValue: null,
      dictType: '',
      props: {},
      extra: '',
      formGridSpan: 1,
      formMode: 'InputNumber',
      formRole: 'none',
      goName: name,
      goType: 'int64',
      id: 0,
      index: name === 'id' ? 'PRI' : '',
      isPrimary: name === 'id',
      isAllowNull: 'NO',
      isEdit: name !== 'id',
      isExport: true,
      isList: true,
      isQuery: false,
      isSort: false,
      length: 0,
      name,
      queryWhere: '=',
      refTable,
      required: true,
      sqlType: 'bigint',
      tsName: name,
      tsType: 'string',
      unique: false,
      width: 100,
    });
    const columns = [
      { ...savedColumn('id', ''), id: 1 },
      {
        ...savedColumn('dept_id', 'admin_dept'),
        id: 2,
        formMode: 'TreeSelect',
        queryWhere: '=',
        props: { fixed: 'right', placeholder: 'Choose department' },
      },
      {
        ...savedColumn('status', ''),
        dataType: 'integer',
        sqlType: 'integer',
        goType: 'int',
        tsType: 'number',
        props: { fixed: 'left', placeholder: 'Select status' },
        id: 3,
        align: 'right',
        defaultValue: 0,
        dictType: 'sys_common_status',
        formGridSpan: 2,
        formMode: 'Select',
        isExport: false,
        isSort: true,
        unique: true,
      },
    ];
    api.route.params.id = 'gen-3';
    api.detail.mockResolvedValue({
      businessName: 'Orders',
      genType: 10,
      id: 'gen-3',
      masterColumns: columns,
      dbName: 'test-db',
      genTemplate: 2,
      moduleName: 'shop',
      options: {
        autoOps: ['forcedCover'],

        visualFields: ['id', 'dept_id', 'status'],
        menu: { icon: 'lucide:box', name: 'Orders', pid: 'menu-shop' },
        presetStep: { formGridCols: 2 },
        tree: { pidColumn: '', titleColumn: '' },
      },
      schemaName: 'shared',
      tableComment: 'Orders',
      tableName: 'shop_order',
      varName: 'Order',
    });
    const host = await mount(VisualEditor);
    expect(api.detail).toHaveBeenCalledWith('gen-3');
    expect(api.tables).not.toHaveBeenCalled();
    expect(host.querySelector('[data-test="icon-picker"]')?.textContent).toBe('lucide:box');
    const footer = host.querySelector('.visual-shell .visual-footer')!;
    await click(buttonIn(footer, 'dev.texts.next'));
    await click(buttonIn(footer, 'dev.texts.previewCode'));

    const params = savedConfig();
    expect(JSON.parse(params.masterColumns)).toEqual(columns);
    expect(params).toMatchObject({ dbName: 'test-db', genTemplate: 2, id: 'gen-3' });
    expect(params.options).toMatchObject({
      autoOps: ['forcedCover'],

      visualFields: ['id', 'dept_id', 'status'],
    });
    // 即使页面意外改动只读属性，重排后的已有列也只应写入展示设置。
    const [id, department, status] = columns.map((column) => masterColumnToField(column));
    const copied = tableColumnToField(column('status_2'));
    const edited = fieldsToMasterColumns([
      copied,
      { ...status!, name: 'order_status', dc: 'Order status', sqlType: 'text', isQuery: true },
      department!,
      id!,
    ]);
    expect(edited[0]).toMatchObject({ id: 4, name: 'status_2', dictType: '' });
    expect(edited[1]).toMatchObject({
      id: 3,
      name: 'status',
      dc: 'Order status',
      goName: 'status',
      tsName: 'status',
      sqlType: 'integer',
      isQuery: true,
      isExport: false,
      dictType: 'sys_common_status',
    });
    expect(edited.slice(2)).toEqual([columns[1], columns[0]]);
  });

  it('locks the source during table creation and refreshes candidates before column import completes', async () => {
    const created = Promise.withResolvers<{ tableName: string }>();
    const imported = Promise.withResolvers<GenApi.ColumnItem[]>();
    api.createTable.mockReturnValueOnce(created.promise);
    api.columns.mockReturnValueOnce(imported.promise);
    const host = await mount(VisualEditor);
    await click(host.querySelectorAll('.source-card')[1]);
    const designer = host.querySelector('.create-table-designer')!;
    await typeInto(designer.querySelector('[data-field="tableName"] input'), 'shop_coupon');
    await click(buttonIn(designer, 'dev.texts.createAndImport'));
    const existing = host.querySelectorAll<HTMLButtonElement>('.source-card')[0]!;
    await click(existing);
    expect(existing.disabled).toBe(true);
    expect(api.list).not.toHaveBeenCalled();
    expect(host.contains(designer)).toBe(true);
    api.tables.mockResolvedValue([{ tableComment: 'Coupons', tableName: 'shop_coupon' }]);
    created.resolve({ tableName: 'shop_coupon' });
    await flush();
    expect(api.tables).toHaveBeenCalledTimes(2);
    expect(existing.disabled).toBe(false);
    imported.reject(new Error('column import failed'));
    await flush();
    await selectTable(host, 'shop_coupon');
    expect(api.columns).toHaveBeenCalledTimes(2);
  });

  it('imports the fields of a table created in the designer', async () => {
    api.createTable.mockResolvedValue({ tableName: 'shop_coupon' });
    const host = await mount(VisualEditor);

    await click(host.querySelectorAll('.source-card')[1]);
    const designer = host.querySelector('.create-table-designer')!;
    await click(buttonIn(designer, 'dev.texts.sortOrder'));
    await typeInto(designer.querySelector('[data-field="tableName"] input'), 'shop_coupon');
    await typeInto(designer.querySelector('[data-field="tableComment"] input'), 'Coupons');
    await click(buttonIn(designer, 'dev.texts.createAndImport'));

    expect(api.createTable).toHaveBeenCalledWith(
      expect.objectContaining({ tableName: 'shop_coupon' }),
    );
    expect(api.createTable.mock.lastCall![0].columns).toContainEqual(
      expect.objectContaining({ name: 'sort', sqlType: 'integer' }),
    );
    expect(api.columns).toHaveBeenCalledWith('shop_coupon', 'shared');
    expect(host.querySelector<HTMLInputElement>('[data-field="tableName"] input')?.value).toBe(
      'shop_coupon',
    );
    expect(host.querySelector<HTMLInputElement>('[data-field="varName"] input')?.value).toBe(
      'ShopCoupon',
    );
    expect(host.querySelector<HTMLInputElement>('[data-field="tableComment"] input')?.value).toBe(
      'Coupons',
    );
    expect(host.querySelector<HTMLInputElement>('[data-field="businessName"] input')?.value).toBe(
      'Coupons',
    );
  });

  // 文案随语言切换重新计算的行为见下面「developer tool texts follow the interface language」。
  it('leaves no unused developer-tool messages in the language pack', () => {
    const devSources = globSync(['*.vue', 'modules/*.{ts,vue}'], { cwd: routePath('..') }).map(
      (file) => readSource(`../${file}`),
    );
    const zh = JSON.parse(readSource('../../../../locales/langs/zh-CN/dev.json')).texts as Record<
      string,
      string
    >;
    const references = new Set<string>(
      devSources.flatMap((source) =>
        [...source.matchAll(/\$t\(\s*['"]dev\.texts\.([^'"]+)['"]/g)].map((match) => match[1]!),
      ),
    );

    // 语言包里不留开发工具已经不用的词条。
    expect([...references].toSorted()).toEqual(Object.keys(zh).toSorted());
  });

  it('recomputes field-library labels when the active locale changes', async () => {
    const fieldLibrary = await import('../modules/field-library');
    const zhDev = JSON.parse(readSource('../../../../locales/langs/zh-CN/dev.json')) as {
      texts: Record<string, string>;
    };
    const enDev = JSON.parse(readSource('../../../../locales/langs/en-US/dev.json')) as {
      texts: Record<string, string>;
    };
    const previousLocale = i18n.global.locale.value;
    const previousEn = i18n.global.getLocaleMessage('en-US');
    const previousZh = i18n.global.getLocaleMessage('zh-CN');

    try {
      i18n.global.setLocaleMessage('zh-CN', { ...previousZh, dev: zhDev });
      i18n.global.setLocaleMessage('en-US', { ...previousEn, dev: enDev });

      i18n.global.locale.value = 'zh-CN';
      expect(fieldLibrary.commonFields.value.find((field) => field.name === 'id')?.comment).toBe(
        zhDev.texts.primaryKey,
      );

      i18n.global.locale.value = 'en-US';
      expect(fieldLibrary.commonFields.value.find((field) => field.name === 'id')?.comment).toBe(
        enDev.texts.primaryKey,
      );
    } finally {
      i18n.global.setLocaleMessage('en-US', previousEn);
      i18n.global.setLocaleMessage('zh-CN', previousZh);
      i18n.global.locale.value = previousLocale;
    }
  });
});

describe('developer tool texts follow the interface language', () => {
  const field = { ...tableColumnToField(column('title')), queryWhere: '=' };
  const selects = {
    dictTypes: [],
    formModes: [],
    formRoles: [],
    genTypes: [],
    queryWheres: [],
    tableAligns: [],
  };

  function useTexts(zh: Record<string, string>, en: Record<string, string>) {
    i18n.global.setLocaleMessage('zh-CN', { dev: { texts: zh } });
    i18n.global.setLocaleMessage('en-US', { dev: { texts: en } });
    i18n.global.locale.value = 'zh-CN';
  }

  async function switchToEnglish() {
    i18n.global.locale.value = 'en-US';
    await flush();
  }

  it('relabels the generator list columns', async () => {
    useTexts({ generationType: '生成类型' }, { generationType: 'Generation type' });
    const host = await mount(GenList);
    const header = () => host.querySelector('.ant-table-thead')?.textContent ?? '';
    expect(header()).toContain('生成类型');

    await switchToEnglish();
    expect(header()).toContain('Generation type');
    expect(header()).not.toContain('生成类型');
  });

  it('relabels the data source cards of the visual generator', async () => {
    useTexts({ createANewTable: '新建表' }, { createANewTable: 'New table' });
    const host = await mount(VisualEditor);
    expect(texts(host, '.source-card__title')).toContain('新建表');

    await switchToEnglish();
    expect(texts(host, '.source-card__title')).toContain('New table');
  });

  it('relabels the field library groups', async () => {
    useTexts({ commonFields: '常用字段' }, { commonFields: 'Common fields' });
    const host = await mount(FieldConfigTable, {
      modelValue: [],
      schemaFields: [],
      tableName: 'shop_order',
      selects,
      tableOptions: [],
    });
    expect(texts(host, '.ant-collapse-header')).toContain('常用字段');

    await switchToEnglish();
    expect(texts(host, '.ant-collapse-header')).toContain('Common fields');
  });

  it('relabels the query operator of the selected field', async () => {
    useTexts({ equals: '等于' }, { equals: 'Equals' });
    const host = await mount(FieldPropertyPanel, {
      field,
      selects,
      tableName: 'shop_order',
      tableOptions: [],
    });
    const operator = () => texts(host, '.ant-select-selection-item');
    expect(operator()).toContain('等于');

    await switchToEnglish();
    expect(operator()).toContain('Equals');
  });
});
