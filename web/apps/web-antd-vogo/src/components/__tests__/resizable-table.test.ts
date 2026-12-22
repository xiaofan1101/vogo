import { createApp, defineComponent, h, nextTick, reactive, resolveComponent } from 'vue';

import { localeDirection } from '@vben/locales';

import { ConfigProvider } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';
import { useListSorting } from '#/composables/use-list-sorting';

import { RESIZE_KEY_ATTRIBUTE } from '../resizable-table/column-resize';
import { currentPageRows } from '../resizable-table/export-page';

// 表格先按字段权限过滤列；这里的页面没有声明字段权限资源，列全部可见，只需让读取权限的依赖可用。
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: '' }) }));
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

/** 通过应用入口注册组件，和业务页面一样用 <a-table> 渲染。 */
async function renderPage(
  props: Record<string, unknown>,
  slots: Record<string, unknown> = {},
  host = document.createElement('div'),
) {
  document.body.append(host);
  const Page = defineComponent({
    setup() {
      const table = () => h(resolveComponent('a-table'), props, slots);
      if (!host.lang) return table;
      const direction = localeDirection(host.lang);
      return () => h(ConfigProvider, { direction }, table);
    },
  });
  const app = createApp(Page);
  registerAntdComponents(app);
  app.mount(host);
  cleanups.push(() => {
    app.unmount();
    host.remove();
  });
  await nextTick();
  return host;
}

function unmountPages() {
  cleanups.splice(0).forEach((cleanup) => cleanup());
}

afterEach(() => {
  unmountPages();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** 单独推进尺寸通知和动画帧，检查通知期间是否触发布局变化。 */
function stubResizeObserver() {
  vi.useFakeTimers({ toFake: ['requestAnimationFrame', 'cancelAnimationFrame'] });
  const observers = new Set<() => void>();
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private callback: ResizeObserverCallback) {}
      disconnect() {}
      observe(element: Element) {
        observers.add(() =>
          this.callback(
            [
              {
                target: element,
                contentRect: element.getBoundingClientRect(),
              } as ResizeObserverEntry,
            ],
            this,
          ),
        );
      }
      unobserve() {}
    },
  );
  return async () => {
    for (const notify of [...observers]) notify();
    await nextTick();
  };
}

async function nextFrame() {
  vi.advanceTimersToNextFrame();
  await nextTick();
}

it('uses middle rows by default and restores them after leaving compact mode', async () => {
  const props = reactive<Record<string, unknown>>({ columns: COLUMNS, pagination: false });
  const host = await renderPage(props);
  expect(host.querySelector('.ant-table-middle')).not.toBeNull();

  props.size = 'small';
  await nextTick();
  expect(host.querySelector('.ant-table-small')).not.toBeNull();

  props.size = undefined;
  await nextTick();
  expect(host.querySelector('.ant-table-middle')).not.toBeNull();
});

describe('fixed columns', () => {
  async function renderFixedTable(lang: string, start: 'left' | 'right', end: 'left' | 'right') {
    const host = document.createElement('div');
    host.lang = lang;
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    try {
      await renderPage(
        {
          columns: [
            { dataIndex: 'name', title: '名称', fixed: start, width: 180 },
            { dataIndex: 'status', title: '状态', width: 120 },
            { key: 'action', title: '操作', fixed: end, width: 90 },
          ],
          dataSource: [{ id: '1', name: 'Admin' }],
          rowKey: 'id',
          pagination: false,
        },
        {},
        host,
      );
      // Ant Design Vue 在挂载后的下一个任务中校验固定列顺序。
      await new Promise((resolve) => setTimeout(resolve, 0));
      return { host, warnings: error.mock.calls.map(([message]) => message) };
    } finally {
      error.mockRestore();
    }
  }

  it.each([
    ['zh-CN', 'left', 'right'],
    ['en-US', 'left', 'right'],
    ['ar-EG', 'right', 'left'],
  ])('pins the correct edges without warnings in %s', async (lang, start, end) => {
    const { host, warnings } = await renderFixedTable(lang, 'left', 'right');
    expect(warnings).toEqual([]);
    expect(host.querySelector(`th.ant-table-cell-fix-${start}`)?.textContent).toContain('名称');
    expect(host.querySelector(`th.ant-table-cell-fix-${end}`)?.textContent).toContain('操作');
  });

  it.each(['zh-CN', 'ar-EG'])('still reports misplaced fixed columns in %s', async (lang) => {
    const { warnings } = await renderFixedTable(lang, 'right', 'left');
    expect(warnings).toContainEqual(expect.stringContaining("missing `fixed='left'`"));
    expect(warnings).toContainEqual(expect.stringContaining("missing `fixed='right'`"));
  });
});

describe('horizontal table scrolling', () => {
  it('waits for the latest width before changing the layout and stops measuring on unmount', async () => {
    const resize = stubResizeObserver();
    const host = await renderPage({ columns: COLUMNS, pagination: false });
    const body = host.querySelector<HTMLElement>('.ant-table-content')!;
    let width = 350;
    const scrollWidth = vi.fn(() => 900);
    Object.defineProperties(body, {
      clientWidth: { get: () => width },
      scrollWidth: { get: scrollWidth },
    });
    const slider = () => host.querySelector<HTMLInputElement>('.table-scrollbar input');
    await resize();
    width = 425;
    await resize();
    expect(slider()).toBeNull();
    await nextFrame();
    expect(slider()?.max).toBe('475');
    expect(scrollWidth).toHaveBeenCalledOnce();

    width = 950;
    await resize();
    expect(slider()).not.toBeNull();
    unmountPages();
    await nextFrame();
    expect(scrollWidth).toHaveBeenCalledOnce();
  });

  it.each(['ltr', 'rtl'])(
    'keeps the %s slider, buttons and native scrolling in sync',
    async (dir) => {
      const resize = stubResizeObserver();
      const parent = document.createElement('div');
      parent.dir = dir;
      parent.className = 'business-data-view__body';
      const host = await renderPage(
        {
          columns: COLUMNS,
          dataSource: [{ id: '1', name: 'menu' }],
          rowKey: 'id',
          pagination: false,
          mainTable: true,
        },
        {},
        parent,
      );
      const body = host.querySelector<HTMLElement>('.ant-table-content')!;
      body.style.direction = dir;
      let width = 360;
      Object.defineProperties(body, {
        clientWidth: { get: () => width },
        scrollWidth: { value: 1250 },
      });
      await resize();
      await nextFrame();
      const slider = host.querySelector<HTMLInputElement>('input[type=range]')!;
      expect(slider?.max).toBe('890');
      expect(host.querySelector('.ant-pagination')).toBeNull();
      const sign = dir === 'rtl' ? -1 : 1;
      body.scrollTop = 150;
      slider.value = '250';
      slider.dispatchEvent(new Event('input'));
      expect(body.scrollLeft).toBe(sign * 250);
      slider.nextElementSibling?.dispatchEvent(new MouseEvent('click'));
      expect(Math.abs(body.scrollLeft)).toBeGreaterThan(250);
      expect(body.scrollTop).toBe(150);
      body.scrollLeft = sign * 890;
      body.dispatchEvent(new Event('scroll'));
      await nextTick();
      expect(slider.value).toBe('890');
      expect(slider.nextElementSibling?.hasAttribute('disabled')).toBe(true);
      slider.previousElementSibling?.dispatchEvent(new MouseEvent('click'));
      expect(Math.abs(body.scrollLeft)).toBeLessThan(890);
      width = 1400;
      await resize();
      await nextFrame();
      expect(host.querySelector('input[type=range]')).toBeNull();
    },
  );

  it('moves the slider to the new scroll body after the table gains or loses a vertical scroll', async () => {
    const resize = stubResizeObserver();
    const props = reactive<Record<string, unknown>>({
      columns: COLUMNS,
      dataSource: [{ id: '1', name: 'menu' }],
      rowKey: 'id',
      pagination: false,
    });
    const host = await renderPage(props);
    const overflow = (selector: string) => {
      const body = host.querySelector<HTMLElement>(selector)!;
      Object.defineProperties(body, {
        clientWidth: { value: 360 },
        scrollWidth: { value: 1250 },
      });
      return body;
    };
    const sliderBesides = (body: HTMLElement) =>
      body.parentElement?.querySelector(':scope > .table-scrollbar input[type=range]');

    props.scroll = { y: 200 };
    await nextTick();
    const fixedHeaderBody = overflow('.ant-table-body');
    await resize();
    await nextFrame();
    expect(sliderBesides(fixedHeaderBody)).not.toBeNull();

    props.scroll = undefined;
    await nextTick();
    const contentBody = overflow('.ant-table-content');
    await resize();
    await nextFrame();
    expect(sliderBesides(contentBody)).not.toBeNull();
  });
});

describe('every <a-table> gets resizable columns', () => {
  it('exports numeric order values but not the sibling move controls', async () => {
    const columns = [
      { dataIndex: 'name', title: '名称', width: 180 },
      { key: 'siblingOrder', title: '移动', width: 116 },
      { dataIndex: 'sort', title: '排序', width: 90 },
      { key: 'action', title: '操作', width: 100 },
    ];
    const host = await renderPage({
      columns,
      dataSource: [{ id: '1', name: '菜单', sort: 0 }],
      rowKey: 'id',
      pagination: false,
    });
    expect(currentPageRows(host, columns)).toEqual([
      ['名称', '排序'],
      ['菜单', '0'],
    ]);
  });

  it('truncates the displayed text without exposing raw values or clipping controls', async () => {
    const display = '平台测试-运营负责人（平台测试-客服）';
    const edit = vi.fn();
    const host = await renderPage(
      {
        columns: [
          { dataIndex: 'name', title: '姓名', width: 100 },
          { dataIndex: 'contact', title: '电话', width: 100, customRender: () => '123****4567' },
          { dataIndex: 'note', title: '备注', width: 100, ellipsis: false },
          { key: 'action', title: '操作', width: 100 },
        ],
        dataSource: [{ id: 1, contact: '12300004567', name: display, note: '保留原样' }],
        pagination: false,
        rowKey: 'id',
        scroll: { x: 'max-content' },
      },
      {
        bodyCell: ({ column }: { column: { key?: string } }) =>
          column.key === 'action' ? h('button', { onClick: edit }, '编辑') : undefined,
      },
    );
    const cells = host.querySelectorAll('tbody tr.ant-table-row td');
    expect(host.querySelector('table')?.style.tableLayout).toBe('fixed');
    expect(cells[0]?.querySelector('[title]')?.getAttribute('title')).toBe(display);
    expect(cells[1]?.querySelector('[title]')?.getAttribute('title')).toBe('123****4567');
    expect(host.innerHTML).not.toContain('12300004567');
    expect(cells[2]?.textContent).toBe('保留原样');
    expect(cells[2]?.querySelector('[title]')).toBeNull();
    expect(cells[3]?.querySelector('[title]')).toBeNull();
    cells[3]?.querySelector('button')?.click();
    expect(edit).toHaveBeenCalledOnce();
  });

  it('gives separate lines of a compound cell their own tooltip and preserves custom hints', async () => {
    const host = await renderPage(
      {
        columns: [
          { key: 'environment', title: '环境', width: 140 },
          { key: 'error', title: '错误', width: 100 },
        ],
        dataSource: [{ id: 1 }],
        rowKey: 'id',
        pagination: false,
      },
      {
        bodyCell: ({ column }: { column: { key: string } }) =>
          column.key === 'environment'
            ? [h('div', '华南区生产环境'), h('div', { title: '自定义提示' }, 'SOUTH-PROD')]
            : h('span', { class: 'error' }, '任务执行超时'),
      },
    );
    const hints = [...host.querySelectorAll('tbody tr.ant-table-row td [title]')].map((element) =>
      element.getAttribute('title'),
    );
    expect(hints).toEqual(['华南区生产环境', '自定义提示', '任务执行超时']);
    expect(host.querySelector('span.error')?.textContent).toBe('任务执行超时');
  });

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

  it('resizes the visible column and forwards the drag event through the global table', async () => {
    const onResizeColumn = vi.fn();
    const host = await renderPage({
      columns: COLUMNS,
      dataSource: [],
      onResizeColumn,
      pagination: false,
    });
    const header = host.querySelector<HTMLElement>('th[data-resize-key="name"]')!;
    // happy-dom 没有布局，补上表头宽度和鼠标左键，事件仍走 antd 的拖动把手。
    header.getBoundingClientRect = () => new DOMRect(0, 0, 200, 40);
    function mouse(type: string, x: number) {
      const event = new MouseEvent(type, { bubbles: true, button: 0, clientX: x });
      return Object.defineProperties(event, { which: { value: 1 }, pageX: { value: x } });
    }
    header.querySelector('.ant-table-resize-handle')!.dispatchEvent(mouse('mousedown', 200));
    document.documentElement.dispatchEvent(mouse('mousemove', 260));
    document.documentElement.dispatchEvent(mouse('mouseup', 260));
    await vi.waitFor(() => {
      expect(host.querySelector<HTMLTableElement>('table')?.style.width).toBe('470px');
    });
    expect(onResizeColumn).toHaveBeenCalledWith(
      260,
      expect.objectContaining({ dataIndex: 'name' }),
    );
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
  it('keeps space for the main pager through loading without creating selectable filler rows', async () => {
    const host = document.createElement('div');
    host.className = 'business-data-view__body';
    const props = reactive({
      columns: COLUMNS,
      dataSource: [] as { id: number }[],
      rowKey: 'id',
      pagination: { total: 0, pageSize: 10 },
      rowSelection: {},
      loading: true,
    });
    await renderPage(props, {}, host);
    const footer = host.querySelector('.app-table__total');
    expect(footer?.classList.contains('app-table__total--small')).toBe(true);
    expect(footer?.textContent).toBe('');
    props.loading = false;
    await nextTick();
    expect(footer?.textContent).toBe('共 0 条');
    props.dataSource = [{ id: 1 }, { id: 2 }];
    props.pagination.total = 2;
    await nextTick();
    expect(host.querySelectorAll('tbody .ant-table-row')).toHaveLength(2);
    expect(host.querySelectorAll('tbody input[type="checkbox"]')).toHaveLength(2);
    expect(host.querySelector('.ant-pagination-mini')).not.toBeNull();
    expect(host.querySelector('.ant-pagination-total-text')?.textContent).toBe('共 2 条');
    expect(host.contains(footer)).toBe(false);
    const embedded = await renderPage({
      ...props,
      loading: true,
      dataSource: [],
      pagination: { total: 0 },
    });
    expect(embedded.querySelector('.app-table__total')).toBeNull();
  });

  it('shows the filtered total, follows changes and leaves paging under the control of the page', async () => {
    const pagination = reactive({ current: 1, pageSize: 10, total: 25 });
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
    expect(host.querySelector('.ant-pagination-options-size-changer')).not.toBeNull();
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
      pagination: { total: 25, showTotal: () => '正在统计总数' },
    });
    expect(custom.querySelector('.ant-pagination-total-text')?.textContent).toBe('正在统计总数');
    expect(custom.querySelector('.ant-pagination-options-size-changer')).not.toBeNull();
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

it('can reset a sorted full dataset without another request or a page change callback', async () => {
  const load = vi.fn(async () => {});
  const onChange = vi.fn();
  const page = { current: 3 };
  const sorting = useListSorting(load, page);
  const host = await renderPage({
    columns: COLUMNS,
    dataSource: [
      { id: '1', name: 'api20' },
      { id: '2', name: 'api3' },
    ],
    localSort: ['name'],
    rowKey: 'id',
    pagination: false,
    sorting,
    onChange,
  });
  const first = () => host.querySelector<HTMLElement>('tbody tr[data-row-key]')?.dataset.rowKey;
  host.querySelector<HTMLElement>('th.ant-table-column-has-sorters')!.click();
  await nextTick();
  expect(first()).toBe('2');
  expect(page.current).toBe(1);
  sorting.reset();
  await nextTick();
  expect(first()).toBe('1');
  expect(load).not.toHaveBeenCalled();
  expect(onChange).not.toHaveBeenCalled();
});

it('requests a server sort once per click and never sorts the loaded page locally', async () => {
  const load = vi.fn(async () => {});
  const pageChange = vi.fn();
  const sorting = useListSorting(load, { current: 4, pageSize: 10 });
  const host = await renderPage({
    columns: [{ dataIndex: 'username', title: 'Account', width: 160 }, ...COLUMNS],
    dataSource: [
      { id: '1', username: 'z' },
      { id: '2', username: 'a' },
    ],
    rowKey: 'id',
    pagination: false,
    sortResource: 'user',
    sorting,
    onChange: pageChange,
  });
  const header = () => host.querySelector<HTMLElement>('th.ant-table-column-has-sorters')!;
  expect(host.querySelectorAll('th.ant-table-column-has-sorters')).toHaveLength(1);
  header().querySelector<HTMLElement>('.ant-table-resize-handle')!.click();
  expect(load).not.toHaveBeenCalled();
  for (const direction of ['asc', 'desc', undefined]) {
    if (direction === 'asc') {
      const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true });
      Object.defineProperty(enter, 'keyCode', { value: 13 });
      header().dispatchEvent(enter);
    } else {
      header().click();
    }
    await nextTick();
    expect(sorting.params.sortDirection).toBe(direction);
    const ariaSort: Record<string, string> = { asc: 'ascending', desc: 'descending' };
    expect(header().getAttribute('aria-sort')).toBe(direction ? ariaSort[direction] : null);
    expect(host.querySelector<HTMLElement>('tbody tr[data-row-key]')?.dataset.rowKey).toBe('1');
  }
  expect(load).toHaveBeenCalledTimes(3);
  expect(pageChange).not.toHaveBeenCalled();
});
