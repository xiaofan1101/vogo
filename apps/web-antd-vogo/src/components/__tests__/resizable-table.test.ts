import { createApp, defineComponent, h, nextTick, reactive, resolveComponent } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerResizableTable } from '../resizable-table';
import { RESIZE_KEY_ATTRIBUTE } from '../resizable-table/column-resize';

// 表格先按字段权限过滤列；这里的页面没有声明字段权限资源，列全部可见，只需让读取权限的依赖可用。
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ accessToken: '' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: vi.fn() }));

vi.mock('#/locales', () => ({
  $t: (key: string, params?: { total?: string }) =>
    key === 'page.list.total' ? `共 ${params?.total} 条` : key,
}));
vi.mock('../resizable-table/table-export-button.vue', () => ({ default: { render: () => null } }));

const COLUMNS = [
  { dataIndex: 'name', title: '名称', width: 200 },
  { dataIndex: 'status', title: '状态', width: 120 },
  { key: 'action', title: '操作', width: 90 },
];
const cleanups: (() => void)[] = [];

/** 像页面一样在模板里写 <a-table>：应用装了 Ant Design，再注册可拖动列宽的表格。 */
async function renderPage(props: Record<string, unknown>, slots: Record<string, unknown> = {}) {
  const host = document.createElement('div');
  document.body.append(host);
  const Page = defineComponent({
    setup: () => () => h(resolveComponent('a-table'), props, slots),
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

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
});

describe('every <a-table> gets resizable columns', () => {
  it('labels selectable rows without overriding disabled or custom checkbox properties', async () => {
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: [{ id: 1 }, { id: 2 }],
      pagination: false,
      rowKey: 'id',
      rowSelection: {
        getCheckboxProps: (record: { id: number }) =>
          record.id === 1 ? { disabled: true } : { 'aria-label': 'custom' },
      },
    });
    const boxes = host.querySelectorAll<HTMLInputElement>('tbody .ant-checkbox-input');
    expect(boxes[0]!.disabled).toBe(true);
    expect(boxes[0]!.getAttribute('aria-label')).toBeTruthy();
    expect(boxes[1]!.getAttribute('aria-label')).toBe('custom');
  });

  it('adds drag handles to every column but the last and tags the header cells', async () => {
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: [{ id: 1, name: '张三', status: '启用' }],
      pagination: false,
      rowKey: 'id',
    });

    expect(host.querySelectorAll('.ant-table-resize-handle')).toHaveLength(2);
    expect(
      [...host.querySelectorAll(`th[${RESIZE_KEY_ATTRIBUTE}]`)].map((cell) =>
        cell.getAttribute(RESIZE_KEY_ATTRIBUTE),
      ),
    ).toEqual(['name', 'status', 'action']);
  });

  it('scrolls by the sum of the column widths when the page did not set a scroll width', async () => {
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: [],
      pagination: false,
      rowKey: 'id',
    });

    expect(host.querySelector<HTMLTableElement>('table')?.style.width).toBe('410px');
  });

  it('keeps the scroll width the page set', async () => {
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: [],
      pagination: false,
      rowKey: 'id',
      scroll: { x: 1200 },
    });

    expect(host.querySelector<HTMLTableElement>('table')?.style.width).toBe('1200px');
  });

  it('passes the page slots and other props through to the table', async () => {
    const host = await renderPage(
      {
        class: 'page-table',
        columns: COLUMNS,
        dataSource: [{ id: 1, name: '张三', status: '启用' }],
        pagination: false,
        rowKey: 'id',
      },
      {
        bodyCell: ({ column, text }: { column: { dataIndex?: string }; text: string }) =>
          column.dataIndex === 'status' ? h('em', { class: 'status-cell' }, text) : text,
      },
    );

    // 页面写的 class 放在表格外层（导出按钮也在这一层），页面样式里「.class 后代」的写法照样生效。
    expect(host.querySelector('.page-table > .ant-table-wrapper')).not.toBeNull();
    expect(host.querySelector('.status-cell')?.textContent).toBe('启用');
  });
});

describe('pagination totals', () => {
  it('shows the filtered total, follows changes and leaves paging under the control of the page', async () => {
    const pagination = reactive({ current: 1, pageSize: 10, total: 25, showSizeChanger: true });
    const onChange = vi.fn();
    const host = await renderPage({
      columns: COLUMNS,
      rowKey: 'id',
      dataSource: [{ id: 1 }],
      pagination,
      onChange,
    });
    const label = () => host.querySelector('.ant-pagination-total-text')?.textContent;
    expect(label()).toBe('共 25 条');
    expect(host.querySelector('.ant-pagination-options-size-changer')).not.toBeNull();
    host.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({ current: 2, pageSize: 10, total: 25 }),
      expect.anything(),
      expect.anything(),
      expect.anything(),
    );
    pagination.total = 2;
    await nextTick();
    expect(label()).toBe('共 2 条');
    expect(pagination).not.toHaveProperty('showTotal');
  });
  it('shows zero only after loading and keeps unpaginated tables free of totals', async () => {
    const props = reactive({
      columns: COLUMNS,
      dataSource: [],
      pagination: { total: 0 },
      loading: true,
    });
    const host = await renderPage(props);
    expect(host.textContent).not.toContain('共 0 条');
    props.loading = false;
    await nextTick();
    expect(host.textContent).toContain('共 0 条');
    expect(host.querySelector('.ant-pagination')).toBeNull();
    const detail = await renderPage({ columns: COLUMNS, dataSource: [], pagination: false });
    expect(detail.textContent).not.toContain('共 0 条');
  });
  it('preserves the custom count for large tables and supports local pagination', async () => {
    const custom = await renderPage({
      columns: COLUMNS,
      dataSource: [{ id: 1 }],
      rowKey: 'id',
      pagination: { total: 10_000, showTotal: () => '正在统计总数' },
    });
    expect(custom.querySelector('.ant-pagination-total-text')?.textContent).toBe('正在统计总数');
    const local = await renderPage({
      columns: COLUMNS,
      dataSource: [{ id: 1 }, { id: 2 }],
      rowKey: 'id',
      pagination: { pageSize: 1 },
    });
    expect(local.querySelector('.ant-pagination-total-text')?.textContent).toBe('共 2 条');
    const defaults = await renderPage({ columns: COLUMNS, dataSource: [{ id: 1 }], rowKey: 'id' });
    expect(defaults.querySelector('.ant-pagination-total-text')?.textContent).toBe('共 1 条');
    const compact = await renderPage({
      columns: COLUMNS,
      dataSource: [{ id: 1 }],
      rowKey: 'id',
      pagination: { pageSize: 10, hideOnSinglePage: true },
    });
    expect(compact.textContent).toContain('共 1 条');
    expect(compact.querySelector('.ant-pagination')).toBeNull();
  });
});
