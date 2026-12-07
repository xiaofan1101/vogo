import { createApp, defineComponent, h, nextTick, resolveComponent } from 'vue';

import Antd, { message, Switch, Tag } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  contentType: 'text/csv; charset=utf-8',
  exportFile: vi.fn(),
  save: vi.fn(),
}));

// 表格先按字段权限过滤列；这里的页面没有声明字段权限资源，列全部可见，只需让读取权限的依赖可用。
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ accessToken: '' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('#/api/system/deleted-data', () => ({
  getDeletedDataListApi: vi.fn(),
  previewDeletedDataApi: vi.fn(),
  purgeDeletedDataApi: vi.fn(),
  restoreDeletedDataApi: vi.fn(),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('#/api/core/table-export', () => ({ exportTableFileApi: mocks.exportFile }));
vi.mock('@vben/utils', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  downloadFileFromBlob: mocks.save,
}));

import BusinessDataView from '../business-data-view.vue';
import { registerResizableTable } from '../resizable-table';

const COLUMNS = [
  { dataIndex: 'name', title: '名称', width: 160 },
  { key: 'roles', title: '角色', width: 200 },
  { dataIndex: 'note', title: '备注', width: 200 },
  { key: 'status', title: '状态', width: 100 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 120 },
];
const ROWS = [
  { enabled: true, id: 1, name: '张三', note: '=HYPERLINK("http://x")', roles: ['管理员', '运维'] },
  { enabled: false, id: 2, name: '李四, 北京', note: '-', roles: [] },
];
const HEADER = ['名称', '角色', '备注', '状态'];
const ZHANG = ['张三', '管理员 运维', '=HYPERLINK("http://x")', '启用'];
const LI = ['李四, 北京', '', '-', '停用'];
const PAGED = { current: 1, pageSize: 20, total: 2 };
const cleanups: (() => void)[] = [];

/** 像页面一样在模板里写 <a-table>，用插槽把角色显示成标签、操作列显示成按钮。 */
function table(props: Record<string, unknown>) {
  return h(resolveComponent('a-table'), props, {
    bodyCell: ({ column, record }: { column: { key?: string }; record: (typeof ROWS)[0] }) => {
      if (column.key === 'roles') return record.roles.map((role) => h(Tag, () => role));
      // 开关里同时放着「启用」「停用」两段文字，只显示其中一段。
      if (column.key === 'status') {
        return h(Switch, {
          checked: record.enabled,
          checkedChildren: '启用',
          unCheckedChildren: '停用',
        });
      }
      if (column.key === 'action') return h('a', '编辑');
      return undefined;
    },
  });
}

async function mount(render: () => ReturnType<typeof h>) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(defineComponent({ setup: () => render }));
  app.use(Antd);
  registerResizableTable(app);
  app.mount(host);
  cleanups.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  await nextTick();
  return host;
}

const exportButtons = (host: HTMLElement) => [
  ...host.querySelectorAll<HTMLButtonElement>('[data-test="table-export"]'),
];

async function clickExport(button: HTMLButtonElement) {
  button.click();
  await vi.waitFor(() => expect(mocks.save).toHaveBeenCalled());
}

beforeEach(() => {
  mocks.contentType = 'text/csv; charset=utf-8';
  mocks.exportFile.mockImplementation(async () => ({
    data: new Blob(['file'], { type: mocks.contentType }),
    headers: { 'content-type': mocks.contentType },
  }));
  document.title = '用户管理 - Vogo SaaS';
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 11, 7, 9, 5, 3));
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

describe('table export outside the page frame', () => {
  it('offers the export only for paginated tables that have rows', async () => {
    const paged = await mount(() =>
      table({ columns: COLUMNS, dataSource: ROWS, pagination: PAGED, rowKey: 'id' }),
    );
    const noPaging = await mount(() =>
      table({ columns: COLUMNS, dataSource: ROWS, pagination: false }),
    );
    const empty = await mount(() => table({ columns: COLUMNS, dataSource: [], rowKey: 'id' }));

    expect(exportButtons(paged)).toHaveLength(1);
    expect(exportButtons(paged)[0]!.textContent).toContain('operations.common.export');
    expect(exportButtons(noPaging)).toHaveLength(0);
    expect(exportButtons(empty)).toHaveLength(0);
  });

  it('exports what the page shows, without the selection and action columns or hidden text', async () => {
    const host = await mount(() =>
      table({
        columns: COLUMNS,
        dataSource: ROWS,
        pagination: PAGED,
        rowKey: 'id',
        rowSelection: { selectedRowKeys: [] },
      }),
    );

    await clickExport(exportButtons(host)[0]!);

    expect(mocks.exportFile).toHaveBeenCalledWith([HEADER, ZHANG, LI]);
    expect(mocks.save).toHaveBeenCalledWith(
      expect.objectContaining({ fileName: '用户管理-20261207-090503.csv' }),
    );
  });

  it('names the file after the format the server generated', async () => {
    mocks.contentType = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
    const host = await mount(() =>
      table({ columns: COLUMNS, dataSource: ROWS, pagination: PAGED, rowKey: 'id' }),
    );

    await clickExport(exportButtons(host)[0]!);

    expect(mocks.save).toHaveBeenCalledWith(
      expect.objectContaining({ fileName: '用户管理-20261207-090503.xlsx' }),
    );
  });

  it('exports only the selected rows when any are selected', async () => {
    const host = await mount(() =>
      table({
        columns: COLUMNS,
        dataSource: ROWS,
        pagination: PAGED,
        rowKey: 'id',
        rowSelection: { selectedRowKeys: [2] },
      }),
    );

    await clickExport(exportButtons(host)[0]!);

    expect(mocks.exportFile).toHaveBeenCalledWith([HEADER, LI]);
  });

  it('tells the user when some selected rows are on other pages', async () => {
    const warning = vi.spyOn(message, 'warning');
    const host = await mount(() =>
      table({
        columns: COLUMNS,
        dataSource: ROWS,
        pagination: PAGED,
        rowKey: 'id',
        rowSelection: { preserveSelectedRowKeys: true, selectedRowKeys: [2, 99, 100] },
      }),
    );

    await clickExport(exportButtons(host)[0]!);

    expect(mocks.exportFile).toHaveBeenCalledWith([HEADER, LI]);
    expect(warning).toHaveBeenCalledWith(
      'operations.common.exportSelectedOnPage:{"count":1,"elsewhere":2}',
    );
  });
});

describe('table export inside the page frame', () => {
  it('puts one export button in the toolbar and exports the table that is displayed', async () => {
    const host = await mount(() =>
      h(
        BusinessDataView,
        { title: '用户管理' },
        {
          actions: () => h('button', { 'data-test': 'page-action' }, '新增'),
          default: () => [
            h('div', { style: 'display: none' }, [
              table({ columns: COLUMNS, dataSource: [ROWS[0]], pagination: PAGED, rowKey: 'id' }),
            ]),
            table({ columns: COLUMNS, dataSource: ROWS, pagination: PAGED, rowKey: 'id' }),
          ],
        },
      ),
    );

    const buttons = exportButtons(host);
    expect(buttons).toHaveLength(1);
    // 导出按钮在工具栏操作区，排在页面自己的按钮前面；表格下方不再有按钮。
    const actions = host.querySelector('.list-page-toolbar__actions')!;
    expect(actions.contains(buttons[0]!)).toBe(true);
    expect(
      buttons[0]!.compareDocumentPosition(host.querySelector('[data-test="page-action"]')!),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    await clickExport(buttons[0]!);

    expect(mocks.exportFile).toHaveBeenCalledWith([HEADER, ZHANG, LI]);
  });

  it('puts the export button in the title row when the page has no toolbar', async () => {
    const host = await mount(() =>
      h(
        BusinessDataView,
        { title: '性能诊断' },
        {
          default: () =>
            table({ columns: COLUMNS, dataSource: ROWS, pagination: PAGED, rowKey: 'id' }),
        },
      ),
    );

    const buttons = exportButtons(host);
    expect(buttons).toHaveLength(1);
    expect(host.querySelector('header')!.contains(buttons[0]!)).toBe(true);
  });

  it('hides the export button when no table in the page has rows', async () => {
    const host = await mount(() =>
      h(
        BusinessDataView,
        { title: '用户管理' },
        {
          default: () =>
            table({ columns: COLUMNS, dataSource: [], pagination: PAGED, rowKey: 'id' }),
        },
      ),
    );

    expect(exportButtons(host)).toHaveLength(0);
  });
});
