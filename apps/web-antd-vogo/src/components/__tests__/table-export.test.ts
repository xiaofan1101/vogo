import { createApp, defineComponent, h, nextTick, resolveComponent } from 'vue';

import Antd, { Switch, Tag } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// 表格先按字段权限过滤列；这里的页面没有声明字段权限资源，列全部可见，只需让读取权限的依赖可用。
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ accessToken: '' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: vi.fn() }));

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
const cleanups: (() => void)[] = [];
let downloaded: { content: string; fileName: string }[] = [];

/** 像页面一样在模板里写 <a-table>，用插槽把角色显示成标签、操作列显示成按钮。 */
async function renderPage(props: Record<string, unknown>) {
  const host = document.createElement('div');
  document.body.append(host);
  const Page = defineComponent({
    setup: () => () =>
      h(resolveComponent('a-table'), props, {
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
      }),
  });
  const app = createApp(Page);
  app.use(Antd);
  registerResizableTable(app);
  app.mount(host);
  cleanups.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  return host;
}

const exportButton = (host: HTMLElement) =>
  host.querySelector<HTMLButtonElement>('[data-test="table-export-page"]');

beforeEach(() => {
  downloaded = [];
  document.title = '用户管理 - Vogo SaaS';
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 11, 7, 9, 5, 3));
  vi.spyOn(URL, 'createObjectURL').mockImplementation(() => 'blob:table');
  vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    const blob = vi.mocked(URL.createObjectURL).mock.lastCall?.[0] as Blob;
    void blob.text().then((content) => downloaded.push({ content, fileName: this.download }));
  });
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('export the current page of a table', () => {
  it('offers the export for paginated tables that have rows', async () => {
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: ROWS,
      pagination: { current: 1, pageSize: 20, total: 2 },
      rowKey: 'id',
    });

    expect(exportButton(host)?.textContent).toContain('operations.common.exportCurrentPage');
  });

  it('does not offer the export for tables without pagination or without rows', async () => {
    const noPaging = await renderPage({ columns: COLUMNS, dataSource: ROWS, pagination: false });
    const empty = await renderPage({ columns: COLUMNS, dataSource: [], rowKey: 'id' });

    expect(exportButton(noPaging)).toBeNull();
    expect(exportButton(empty)).toBeNull();
  });

  it('exports what the page shows, without the selection and action columns or hidden text', async () => {
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: ROWS,
      pagination: { current: 1, pageSize: 20, total: 2 },
      rowKey: 'id',
      rowSelection: { selectedRowKeys: [] },
    });

    exportButton(host)!.click();
    await vi.waitFor(() => expect(downloaded).toHaveLength(1));

    expect(downloaded[0]!.fileName).toBe('用户管理-20261207-090503.csv');
    expect(downloaded[0]!.content).toBe(
      '﻿名称,角色,备注,状态\r\n' +
        `张三,管理员 运维,"'=HYPERLINK(""http://x"")",启用\r\n` +
        '"李四, 北京",,\'-,停用\r\n',
    );
  });
});
