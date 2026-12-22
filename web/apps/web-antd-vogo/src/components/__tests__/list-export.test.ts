import type { TableExportRegistry } from '../resizable-table/table-export';

import { computed, createApp, h } from 'vue';

import Antd, { message, Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  canCreateListExport,
  exportPermissions,
  useListExport,
} from '#/composables/use-list-export';

import { currentPageIds } from '../resizable-table/export-page';
import TableExportButton from '../resizable-table/table-export-button.vue';

vi.mock(
  '../../../../../../server/internal/service/system/exporttask/generated-permissions.json',
  () => ({
    default: {
      gen_example: {
        permissions: ['gen:example:list', 'gen:example:export'],
        titleKey: 'gen.generated.example.title',
      },
    },
  }),
);
const api = vi.hoisted(() => ({ create: vi.fn(), preview: vi.fn() }));
vi.mock('#/api/system/operations', () => ({
  createExportTaskApi: api.create,
  previewExportTaskApi: api.preview,
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
let missing = '';
vi.mock('@vben/access', () => ({
  useAccess: () => ({ hasAccessByCodes: (codes: string[]) => !codes.includes(missing) }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

let dispose: () => void;
const confirmation = () => vi.spyOn(Modal, 'confirm').mockImplementation(vi.fn());
async function menu(total: number, label = '有效', confirmRequired = false) {
  const scope = useListExport();
  scope.setListExport(
    'dict_data',
    { dictType: 'sys_common_status', label, page: 2, pageSize: 10, filters: '{}' },
    { total },
    ['dictType'],
  );
  api.preview.mockResolvedValue({ total, confirmRequired });
  const items = await openMenu(scope);
  return { filtered: items[2]!, all: items[3]!, scope };
}
async function openMenu(scope: ReturnType<typeof useListExport>, registry?: TableExportRegistry) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () => h(TableExportButton, { registry, listExport: scope.listExport.value }),
  });
  app.use(Antd);
  app.mount(host);
  dispose = () => app.unmount();
  host.querySelector<HTMLButtonElement>('[data-test=table-export]')!.click();
  const items = () => [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')];
  await vi.waitFor(() => expect(items()).toHaveLength(4));
  return items();
}
afterEach(() => {
  missing = '';
  dispose?.();
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('全量导出范围', () => {
  it('未登记导出权限的生成页面不能创建任务', () => {
    expect(canCreateListExport('gen_unregistered_sample', () => true)).toBe(false);
  });
  it.each([0, 1])('生成模块的本页和勾选范围 %i 使用服务端导出列和权限', async (index) => {
    const scope = useListExport();
    scope.setListExport('gen_example', { page: 2, name: 'test', sortBy: 'id' }, { total: 2 });
    api.preview.mockResolvedValue({ total: 1, confirmRequired: false });
    const local = vi.fn();
    const table = document.createElement('table');
    table.innerHTML =
      '<tbody class="ant-table-tbody"><tr class="ant-table-row" data-row-key="9007199254740993"></tr><tr class="ant-table-row ant-table-row-selected" data-row-key="9007199254740995"></tr></tbody>';
    const registry = {
      available: computed(() => true),
      counts: () => ({ count: 2, selected: 1 }),
      pageIds: (selectedOnly: boolean) => currentPageIds(table, selectedOnly),
      register: vi.fn(),
      run: local,
    };
    const items = await openMenu(scope, registry);
    items[index]!.click();
    const filters = {
      name: 'test',
      sortBy: 'id',
      selectedIds: index === 0 ? ['9007199254740993', '9007199254740995'] : ['9007199254740995'],
    };
    await vi.waitFor(() =>
      expect(api.create).toHaveBeenCalledExactlyOnceWith('gen_example', filters, false),
    );
    expect(api.preview).toHaveBeenCalledExactlyOnceWith('gen_example', filters);
    expect(local).not.toHaveBeenCalled();
  });
  it('逐项核对服务端清单，业务权限须全部满足且不额外要求其他权限', () => {
    for (const type of Object.keys(exportPermissions) as (keyof typeof exportPermissions)[]) {
      const codes = ['system:export:create', ...exportPermissions[type]];
      const granted = new Set(codes);
      const allowed = () =>
        canCreateListExport(type, (required) => required.some((code) => granted.has(code)));
      expect(allowed(), type).toBe(true);
      for (const code of codes) {
        granted.delete(code);
        expect(allowed(), [type, code].join('/')).toBe(false);
        granted.add(code);
      }
    }
  });
  it.each(['tenant', 'tenant_package'] as (keyof typeof exportPermissions)[])(
    '逐项缺少 %s 所需权限都会拒绝预检',
    async (type) => {
      const info = vi.spyOn(message, 'info').mockImplementation(vi.fn());
      const { scope, all } = await menu(1);
      for (const key of ['system:export:create', ...exportPermissions[type]]) {
        missing = key;
        scope.setListExport(type, {}, { total: 1 });
        await Promise.resolve();
        all.click();
        await vi.waitFor(() => expect(info).toHaveBeenCalledWith('operations.common.exportDenied'));
        info.mockClear();
        expect(api.preview).not.toHaveBeenCalled();
      }
    },
  );
  it('导出筛选结果保留上下文和有效条件，去掉分页和空字段，是否确认以预检结果为准', async () => {
    const confirm = confirmation();
    const { filtered } = await menu(60_000);
    filtered.click();
    await vi.waitFor(() =>
      expect(api.create).toHaveBeenCalledExactlyOnceWith(
        'dict_data',
        { dictType: 'sys_common_status', label: '有效' },
        false,
      ),
    );
    expect(confirm).not.toHaveBeenCalled();
  });
  it('忽略筛选需先确认，仍保留字典类型限制', async () => {
    const confirm = confirmation();
    const { all } = await menu(8);
    all.click();
    await vi.waitFor(() => expect(confirm).toHaveBeenCalledOnce());
    expect(api.preview).toHaveBeenCalledExactlyOnceWith('dict_data', {
      dictType: 'sys_common_status',
    });
    expect(api.create).not.toHaveBeenCalled();
    confirm.mock.calls[0]![0].onOk?.();
    await vi.waitFor(() =>
      expect(api.create).toHaveBeenCalledExactlyOnceWith(
        'dict_data',
        { dictType: 'sys_common_status' },
        true,
      ),
    );
  });
  it('未筛选时禁用筛选项，后台要求确认时即使少量数据也可取消', async () => {
    const confirm = confirmation();
    const { all, filtered } = await menu(3, '', true);
    expect(filtered.classList.contains('ant-dropdown-menu-item-disabled')).toBe(true);
    expect(filtered.textContent).toContain('operations.common.exportNoFilter');
    all.click();
    await vi.waitFor(() => expect(confirm).toHaveBeenCalledOnce());
    confirm.mock.calls[0]![0].onCancel?.();
    await vi.waitFor(() => expect(document.querySelector('.ant-btn-loading')).toBeNull());
    expect(api.create).not.toHaveBeenCalled();
  });
  it('确认过程中切换了父级不会创建旧任务', async () => {
    const confirm = confirmation();
    const info = vi.spyOn(message, 'info').mockImplementation(vi.fn());
    const { all, scope } = await menu(9);
    all.click();
    await vi.waitFor(() => expect(confirm).toHaveBeenCalledOnce());
    scope.setListExport('dict_data', { dictType: 'other' }, { total: 3 }, ['dictType']);
    await Promise.resolve();
    confirm.mock.calls[0]![0].onOk?.();
    await vi.waitFor(() => expect(info).toHaveBeenCalledWith('operations.common.exportChanged'));
    expect(api.create).not.toHaveBeenCalled();
  });
  it('没有结果时提示并停止', async () => {
    const info = vi.spyOn(message, 'info').mockImplementation(vi.fn());
    const { filtered } = await menu(0);
    filtered.click();
    await vi.waitFor(() => expect(info).toHaveBeenCalledWith('operations.common.exportEmpty'));
    expect(api.create).not.toHaveBeenCalled();
  });

  it('预检失败时停止创建，允许修正筛选后重试', async () => {
    const { filtered } = await menu(9);
    api.preview.mockRejectedValueOnce(new Error('export.too_many_rows'));
    filtered.click();
    await vi.waitFor(() => expect(api.preview).toHaveBeenCalledOnce());
    await vi.waitFor(() => expect(document.querySelector('.ant-btn-loading')).toBeNull());
    expect(api.create).not.toHaveBeenCalled();
    document.querySelector<HTMLButtonElement>('[data-test=table-export]')!.click();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-dropdown:not(.ant-dropdown-hidden)')).toBeTruthy(),
    );
    document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')[2]!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledOnce());
  });
  it('保留有意义的布尔值、零和负数，忽略未填写或分页参数', () => {
    const { listExport, setListExport } = useListExport();
    setListExport(
      'employee',
      {
        pending: false,
        priority: -1,
        status: 0,
        empty: '',
        page: 1,
        pageSize: 20,
        keyword: null,
        other: undefined,
        exactTotal: true,
      },
      { total: 7 },
    );
    expect(listExport.value?.filters).toEqual({ pending: false, priority: -1, status: 0 });
  });
});

it('separates sorting from fixed context and active filters', () => {
  const { setListExport, listExport } = useListExport();
  const order = { sortBy: 'value', sortDirection: 'desc' };
  setListExport('dict_data', { dictType: 'status', page: 2, ...order }, { total: 3 }, ['dictType']);
  expect(listExport.value).toMatchObject({ order, context: { dictType: 'status' }, filters: {} });
  expect(Object.keys(listExport.value!.filters)).toHaveLength(0);
  setListExport('dict_data', { dictType: 'status', status: 0, ...order }, { total: 2 }, [
    'dictType',
  ]);
  expect(listExport.value?.filters).toEqual({ status: 0 });
});

it('drops cleared multi-value filters without dropping a selection or false', () => {
  const { setListExport, listExport } = useListExport();
  setListExport('gen_example', { users: [], enabled: false, tags: ['a'] }, { total: 1 });
  expect(listExport.value?.filters).toEqual({ enabled: false, tags: ['a'] });
});
