import type { Slots } from 'vue';

import type { ListExport } from '#/composables/use-list-export';

import { createApp, h, nextTick, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';
import { setupDatePickerTimezone } from '#/adapter/date-picker-timezone';

import Edit from './generated-controls/edit.vue';
import Index from './generated-controls/index.vue';
import RoleEdit from './generated-list/edit.vue';
import TreeEdit from './generated-tree/edit.vue';
import Tree from './generated-tree/index.vue';

const request = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
const ui = vi.hoisted(() => ({
  scope: undefined as ListExport | undefined,
  readonly: new Set<string>(),
  hidden: new Set<string>(),
}));
vi.mock('#/api/request', () => ({ requestClient: request }));
vi.mock('#/locales', () => ({
  $t: (key: string) => (key === 'core.list.separator' ? ', ' : key),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({
    resource: { value: '' },
    canView: (key: string) => !ui.hidden.has(key),
    canEdit: (key: string) => !ui.readonly.has(key),
  }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    props: ['listExport'],
    emits: ['openDeleted', 'restored'],
    setup(props: { listExport?: ListExport }, { slots }: { slots: Slots }) {
      return () => {
        ui.scope = props.listExport;
        return h('main', [slots.extra?.(), slots.search?.(), slots.default?.()]);
      };
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/resizable-table/table-export-button.vue', () => ({
  default: { render: () => null },
}));
// 避免通过 Iconify 联网拉取图标全集。选取图标仍使用实际的 v-model 协议。
vi.mock('@vben/common-ui', () => ({
  IconPicker: {
    inheritAttrs: false,
    props: ['modelValue', 'placeholder'],
    emits: ['update:modelValue'],
    setup(
      props: { modelValue?: string },
      { emit }: { emit: (key: string, value: string) => void },
    ) {
      return () =>
        h(
          'button',
          {
            class: 'icon',
            type: 'button',
            onClick: () => emit('update:modelValue', 'lucide:home'),
          },
          props.modelValue,
        );
    },
  },
}));

const base = '/admin/gencheck/gen_control_matrix';
const dept = '/admin/gencheck/admin_dept';
const big = '9007199254740993';
const second = '9007199254740995';
const edit = {
  id: big,
  name: 'Record',
  smallValue: -12,
  order: 'reserved',
  keyword: 'short note',
  smallSwitch: 1,
  version: 4,
  smallState: 1,
  intState: 2,
  textChoice: '1',
  smallChoice: 2,
  quantity: 37,
  bigValue: big,
  price: '9007199254740993.3020',
  memo: 'Long text',
  body: '<p>Formatted <strong>body</strong></p>',
  icon: 'lucide:calendar',
  color: '#12AB34',
  enabled: false,
  active: 0,
  rating: 6,
  day: '2026-12-09',
  startedAt: '2026-12-09T00:15:20+08:00',
  zonedAt: '2026-12-08T16:15:20Z',
  state: '1',
  choice: 2,
  states: ['2', '1'],
  choices: ['1', '2'],
  userId: big,
  users: [second, big],
  deptId: second,
  areaId: big,
  photo: big,
  photos: [big, second],
  fileId: second,
  files: [second, big],
  payload: { nested: [false, big], number: 0 },
  phone: '13800000000',
  email: 'me@test.org',
  ip: '2001:db8::2',
  identityCard: '12345678901234567X',
  digits: big,
  amount: '100.23',
};
const detail = {
  ...edit,
  photoUrl: '/photo',
  photosUrls: ['/first', '/second'],
  fileIdUrl: '/file',
  filesUrls: ['/a', '/b'],
};
const listItem = {
  ...edit,
  price: '9007199254740993.3',
  body: 'Formatted body',
  photoName: 'avatar.jpg',
  photoUrl: '/photo',
  photosName: 'cover.jpg',
  photosUrl: '/first',
  fileIdName: 'info.txt',
  fileIdUrl: '/file',
  filesName: 'plan.md',
  filesUrl: '/a',
};
const cleanup: (() => void)[] = [];

function api(
  url: string,
  { params }: { params: { ids?: string[]; includePath?: boolean; table?: string } },
) {
  if (url === `${base}/detail`) return detail;
  if (url === `${base}/list`) return { items: [listItem], total: 1 };
  if (url === '/admin/dict-data/options')
    return {
      items: {
        sys_common_status: [
          { value: '1', label: 'Enabled' },
          { value: '2', label: 'Disabled' },
        ],
      },
    };
  if (url === '/admin/reference/options') {
    const items = (params.ids ?? [big]).map((id) => {
      const name = (params.table === 'admin_user' ? 'User' : 'Dept') + (id === big ? 'One' : 'Two');
      const item = { id, fields: { name } };
      return params.includePath
        ? {
            ...item,
            path: [{ id: '1', fields: { name: 'Root' } }, item],
          }
        : item;
    });
    return { items };
  }
  throw new Error(`Unexpected request ${url}`);
}

beforeEach(() => {
  setupDatePickerTimezone();
  request.get.mockImplementation(async (...args: Parameters<typeof api>) => api(...args));
  request.post.mockResolvedValue({});
  vi.spyOn(message, 'success').mockImplementation(vi.fn());
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  ui.scope = undefined;
  ui.readonly.clear();
  ui.hidden.clear();
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function render(renderPage: () => ReturnType<typeof h>) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: renderPage });
  registerAntdComponents(app);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function field(name: string) {
  const result = document.querySelector<HTMLElement>(`[data-field="${name}"]`);
  if (!result) throw new Error(`No field ${name}`);
  return result;
}
function input(name: string) {
  const result = field(name).querySelector<HTMLInputElement>('input:not([type=color]), textarea');
  if (!result) throw new Error(`No input ${name}`);
  return result;
}

function enter(name: string, value: string) {
  const node = input(name);
  node.value = value;
  node.dispatchEvent(new Event('input', { bubbles: true }));
}

async function button(selector: string) {
  const target = document.querySelector<HTMLButtonElement>(selector);
  expect(target, selector).toBeTruthy();
  target!.click();
  await flush();
}

const save = '.ant-drawer-footer .ant-btn-primary';

describe('generated control matrix', () => {
  it('applies the manual order settings inside the shared editor', async () => {
    await render(() => h(RoleEdit, { open: true, recordId: null }));
    const sort = input('sort');
    expect(sort.disabled).toBe(true);
    expect(sort.placeholder).toContain('placeholders.sort');
    expect(sort.getAttribute('aria-valuemin')).toBe('1');
    expect(sort.getAttribute('aria-valuemax')).toBe('20');
    expect(sort.closest('details')?.style.getPropertyValue('--form-span')).toBe('2');
  });
  it('populates a complete record and saves precise values without sending the signed URLs', async () => {
    await render(() => h(Edit, { open: true, recordId: big }));
    expect(request.get).toHaveBeenCalledWith(`${base}/detail`, { params: { id: big } });
    expect(input('name').placeholder).toContain('placeholders.name');
    expect(input('name').maxLength).toBe(64);
    expect(field('name').style.getPropertyValue('--form-span')).toBe('2');
    expect(
      field('name').closest<HTMLElement>('.form-grid')?.style.getPropertyValue('--form-columns'),
    ).toBe('3');
    for (const key of [
      'name',
      'smallValue',
      'quantity',
      'order',
      'keyword',
      'bigValue',
      'price',
      'memo',
      'color',
      'day',
      'phone',
      'email',
      'ip',
      'identityCard',
      'digits',
      'amount',
    ] as const) {
      expect(input(key).value, key).toBe(String(edit[key]));
    }
    expect(input('memo').getAttribute('rows')).toBe('6');
    expect(field('body').textContent).toContain('Formatted body');
    expect(field('icon').textContent).toContain(edit.icon);
    expect(field('version').querySelectorAll('.ant-rate-star-full')).toHaveLength(4);
    expect(field('smallSwitch').querySelector('.ant-switch-checked')).toBeTruthy();
    for (const name of ['smallState', 'intState', 'textChoice', 'smallChoice'])
      expect(field(name)).toBeTruthy();
    expect(field('rating').querySelectorAll('.ant-rate-star')).toHaveLength(7);
    expect(field('rating').querySelectorAll('.ant-rate-star-full')).toHaveLength(6);
    expect(input('startedAt').value).toBe(formatDateTime(edit.startedAt));
    expect(input('zonedAt').value).toBe(formatDateTime(edit.zonedAt));
    expect(field('choice').querySelector('.ant-radio-wrapper-checked')?.textContent).toContain(
      'Disabled',
    );
    expect(field('state').textContent).toContain('Enabled');
    expect(field('states').querySelectorAll('.ant-select-selection-item')).toHaveLength(2);
    expect(field('choices').querySelectorAll('input:checked')).toHaveLength(2);
    expect(field('userId').textContent).toContain('UserOne');
    expect(field('users').textContent).toMatch(/UserTwo.*UserOne/);
    expect(field('deptId').textContent).toContain('DeptTwo');
    expect(field('areaId').textContent).toContain('Root / DeptOne');
    expect(field('photo').querySelector('img')?.getAttribute('src')).toBe('/photo');
    expect(field('photos').querySelectorAll('img')).toHaveLength(2);
    expect(field('photos').querySelector('input')?.accept).toBe('image/*');
    expect(field('fileId').querySelector('a')?.getAttribute('href')).toBe('/file');
    expect(field('files').querySelectorAll('a')).toHaveLength(2);
    expect(JSON.parse(input('payload').value)).toEqual(edit.payload);
    await button(save);
    expect(request.post).toHaveBeenCalledExactlyOnceWith(`${base}/update`, edit);
    expect(
      request.get.mock.calls.filter(([url]) => String(url).includes('attachment')),
    ).toHaveLength(0);
  });

  it('validates JSON and roles before submitting changes through the bound controls', async () => {
    await render(() => h(Edit, { open: true, recordId: big }));
    enter('phone', 'abc');
    enter('payload', '{');
    await flush();
    await button(save);
    expect(request.post).not.toHaveBeenCalled();
    expect(field('payload').textContent).toContain('rules.payload');
    expect(field('phone').textContent).toContain('rules.phone');
    enter('phone', '13900000000');
    enter('payload', JSON.stringify('𠮷'.repeat(25_600)));
    await flush();
    await button(save);
    expect(request.post).not.toHaveBeenCalled();
    expect(field('payload').textContent).toContain('rules.payload');
    enter('payload', '[0, "1"]');
    enter('price', '9007199254740995.4321');
    enter('bigValue', second);
    enter('memo', 'Modified');
    enter('color', '#345678');
    field('enabled').querySelector('button')!.click();
    field('active').querySelector('button')!.click();
    field('icon').querySelector('button')!.click();
    field('choice').querySelector<HTMLInputElement>('input')!.click();
    field('photos').querySelector('button')!.click();
    field('files').querySelector('button')!.click();
    await flush();
    await button(save);
    expect(request.post).toHaveBeenCalledExactlyOnceWith(`${base}/update`, {
      ...edit,
      phone: '13900000000',
      payload: [0, '1'],
      price: '9007199254740995.4321',
      bigValue: second,
      memo: 'Modified',
      color: '#345678',
      enabled: true,
      active: 1,
      icon: 'lucide:home',
      choice: 1,
      photos: [second],
      files: [big],
    });
  });

  it('ignores stale details and observes disabled and hidden fields', async () => {
    const stale = Promise.withResolvers<typeof detail>();
    request.get.mockReturnValueOnce(stale.promise);
    ui.hidden.add('ip');
    ui.readonly.add('icon');
    ui.readonly.add('body');
    const id = ref<null | string>(big);
    await render(() => h(Edit, { open: true, recordId: id.value }));
    id.value = null;
    await flush();
    stale.resolve(detail);
    await flush();
    expect(input('name').value).toBe('');
    expect(input('icon').disabled).toBe(true);
    expect(document.querySelector('[data-field="ip"]')).toBeNull();
    expect(field('body').querySelector('[contenteditable=true]')).toBeNull();
    enter('name', 'new');
    await flush();
    await button(save);
    expect(request.post).toHaveBeenCalledExactlyOnceWith(`${base}/create`, {
      name: 'new',
      active: 1,
      smallSwitch: 1,
      enabled: false,
      payload: undefined,
    });
  });

  it('filters multi-value fields with ID strings, preserving the dictionary and reference types', async () => {
    await render(() => h(Index));
    for (const key of ['states', 'users']) {
      const selector = field(key).querySelector('.ant-select-selector')!;
      selector.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      await flush();
      const options = document.querySelectorAll<HTMLElement>(
        '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option',
      );
      const option = [...options].find(
        (entry) => entry.textContent?.trim() === (key === 'states' ? 'Enabled' : 'UserOne'),
      );
      expect(option, key).toBeTruthy();
      option!.click();
      await flush();
      selector.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      await flush();
    }
    await button('button[type="submit"]');
    expect(request.get).toHaveBeenCalledWith('/admin/gencheck/gen_control_matrix/list', {
      params: { page: 1, pageSize: 10, states: ['1'], users: [big] },
    });
  });

  it('shows each display type and exports the applied filter snapshot', async () => {
    await render(() => h(Index));
    const row = document.querySelector<HTMLElement>('tr.ant-table-row')!;
    const text = row.textContent;
    for (const value of [
      'Record',
      big,
      edit.price.replace('.3020', '.3000'),
      'Formatted body',
      edit.color,
      edit.day,
      formatDateTime(edit.startedAt),
      'Disabled',
      'Enabled',
      'UserTwo, UserOne',
      'DeptTwo',
      'Root / DeptOne',
      'info.txt',
      'plan.md',
    ])
      expect(text, value).toContain(value);
    expect(row.querySelectorAll('.ant-switch-disabled')).toHaveLength(3);
    expect(row.querySelectorAll('.ant-rate-star-full')).toHaveLength(10);
    expect(row.querySelectorAll('.list-thumbnail')).toHaveLength(2);
    expect(row.querySelector('a[href="/a"]')?.textContent).toBe('plan.md');
    expect(row.querySelectorAll('.ant-tag')).toHaveLength(12);
    expect(row.querySelector('script')).toBeNull();
    enter('price', '9007199254740993.3020');
    enter('name', 'search');
    await flush();
    await button('button[type="submit"]');
    expect(request.get).toHaveBeenCalledWith(`${base}/list`, {
      params: { page: 1, pageSize: 10, priceFrom: '9007199254740993.302', name: 'search' },
    });
    enter('name', 'draft');
    expect(ui.scope).toMatchObject({
      type: 'gen_gen_control_matrix',
      filters: { name: 'search', priceFrom: '9007199254740993.302' },
    });
  });
});

describe('generated tree', () => {
  it('loads children on expansion, pages each level and switches to paths when filtering', async () => {
    request.get.mockImplementation(async (_url, { params }) => {
      if (params.name)
        return {
          items: [
            { id: second, name: 'Child', treePath: 'Root / Child', hasChildren: true },
            { id: big, name: 'Child', treePath: 'Other / Child' },
          ],
          total: 2,
        };
      if (params.pid)
        return {
          items: [
            { id: second + params.page, name: `Child ${params.page}`, treeParentName: 'Root' },
          ],
          total: 101,
        };
      return { items: [{ id: big, name: 'Root', hasChildren: true }], total: 1 };
    });
    await render(() => h(Tree));
    expect(request.get).toHaveBeenCalledExactlyOnceWith(`${dept}/list`, {
      params: { page: 1, pageSize: 100 },
    });
    await button('.ant-table-row-expand-icon');
    expect(request.get).toHaveBeenLastCalledWith(`${dept}/list`, {
      params: { pid: big, page: 1, pageSize: 100 },
    });
    expect(document.querySelector('tbody')?.textContent).not.toContain('Child 1');
    expect(document.querySelector(`tr[data-row-key="${second}1"]`)).toBeTruthy();
    await button('.ant-table-row .ant-btn-link');
    expect(request.get).toHaveBeenLastCalledWith(`${dept}/list`, {
      params: { pid: big, page: 2, pageSize: 100 },
    });
    expect(document.querySelector('tbody')?.textContent).not.toContain('Child 2');
    expect(document.querySelector(`tr[data-row-key="${second}2"]`)).toBeTruthy();
    enter('name', 'Child');
    await flush();
    await button('button[type="submit"]');
    expect(document.querySelector('tbody')?.textContent).toContain('Root / Child');
    expect(document.querySelector('tbody')?.textContent).toContain('Other / Child');
    const pinned = document.querySelectorAll<HTMLElement>('thead th.ant-table-cell-fix-left');
    expect([...pinned].map((cell) => cell.dataset.resizeKey)).toEqual([
      undefined, // 勾选列
      'name',
      'id',
    ]);
    expect(document.querySelector('.ant-table-row-expand-icon')).toBeNull();
  });

  it('does not expose search paths when the title field is hidden', async () => {
    ui.hidden.add('name');
    request.get.mockResolvedValue({
      items: [{ id: second, name: 'Child', treePath: 'Other / Child' }],
      total: 1,
    });
    await render(() => h(Tree));
    expect(document.querySelector('tbody')?.textContent).not.toContain('Other / Child');
  });

  it('gets the parent from the module and excludes the edited subtree', async () => {
    request.get.mockImplementation(async (url) =>
      url === `${dept}/detail`
        ? { id: second, name: 'Child', pid: big }
        : { items: [{ id: big, name: 'Root', treePath: 'Root' }], total: 1 },
    );
    await render(() => h(TreeEdit, { open: true, recordId: second }));
    expect(field('pid').textContent).toContain('Root');
    expect(request.get).toHaveBeenCalledWith(`${dept}/list`, {
      params: { nodeId: big, excludeId: second },
    });
    field('pid')
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    expect(request.get).toHaveBeenLastCalledWith(`${dept}/list`, {
      params: { page: 1, pageSize: 100, excludeId: second },
    });
  });
});
