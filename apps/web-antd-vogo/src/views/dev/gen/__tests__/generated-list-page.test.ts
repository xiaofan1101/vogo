import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { registerResizableTable } from '#/components/resizable-table';
import { parseInterfaceTime } from '#/utils/interface-time';

import GeneratedListPage from './generated-list/index.vue';

// 挂载代码生成器生成的列表页（generated-list 是 golden：internal/service/devtool 的 TestGeneratedListPageGoldenIsCurrent
// 让它和生成器的模板保持一致，只把接口文件和「更多筛选」字段的引用换成同目录的 ./api 和测试垫片），断言搜索栏每一类查询、「更多筛选」、分页和
// 批量操作发出的请求：页面和生成的接口文件按真实代码运行，只替换掉请求客户端和与本测试无关的外框、弹窗。
const request = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
const moreFilters = vi.hoisted(() => ({
  values: {} as Record<string, unknown>,
  search: () => {},
}));
const batch = vi.hoisted(() => ({ emit: (_event: string) => {} }));

vi.mock('#/api/request', () => ({ requestClient: request }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: { total: string }) =>
    key === 'page.list.total' ? params?.total : key,
}));
vi.mock('#/components/resizable-table/table-export-button.vue', () => ({
  default: { render: () => null },
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ resource: { value: '' }, canEdit: () => true, canView: () => true }),
}));
vi.mock('#/composables/use-dict-options', async () => {
  const { ref } = await import('vue');
  return {
    useDictOptions: () =>
      ref([
        { label: 'enabled', value: '1' },
        { label: 'disabled', value: '2' },
      ]),
  };
});
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [slots.extra?.(), slots.search?.(), slots.batch?.(), slots.default?.()]);
    },
  },
}));
// 「更多筛选」面板直接改页面传进来的条件对象，点查询时通知页面；这里同样改这个对象再通知。
vi.mock('#/components/list-more-filters.vue', () => ({
  default: {
    props: ['modelValue', 'fields'],
    emits: ['search'],
    setup(
      props: { modelValue: Record<string, unknown> },
      { emit }: { emit: (event: 'search') => void },
    ) {
      moreFilters.values = props.modelValue;
      moreFilters.search = () => emit('search');
      return () => null;
    },
  },
}));
// 批量操作栏本身（确认气泡、权限）另有测试；这里只按它发出的事件检查页面调用的接口。
vi.mock('#/components/table-batch-actions.vue', () => ({
  default: {
    emits: ['delete', 'enable', 'disable', 'clear'],
    setup(_: unknown, { emit }: { emit: (event: string) => void }) {
      batch.emit = emit;
      return () => null;
    },
  },
}));
vi.mock('#/components/dict-select.vue', async () => {
  const { modelStub } = await stubs();
  return { default: modelStub('DictSelect') };
});
vi.mock('#/components/history-range-picker.vue', async () => {
  const { modelStub } = await stubs();
  return { default: modelStub('HistoryRangePicker') };
});
vi.mock('./generated-list/edit.vue', () => ({ default: { render: () => null } }));

type ModelElement = HTMLElement & { setValue: (value: unknown) => void };

// 搜索栏的输入框、下拉、区间选择器换成只记录 v-model 的占位控件：测试直接给控件赋值，相当于用户选好了值。
async function stubs() {
  const { defineComponent: define, h: render } = await import('vue');
  return {
    modelStub: (name: string) =>
      define({
        name,
        inheritAttrs: false,
        props: { value: { default: undefined, type: null } },
        emits: ['update:value'],
        setup(_, { emit }) {
          return () =>
            render('span', {
              class: 'model-stub',
              onVnodeMounted: (vnode: { el: unknown }) => {
                (vnode.el as ModelElement).setValue = (value) => emit('update:value', value);
              },
            });
        },
      }),
  };
}

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const { modelStub } = await stubs();
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(GeneratedListPage) });
  app.use(Antd);
  registerResizableTable(app);
  for (const name of ['a-input', 'a-input-number', 'a-select'])
    app.component(name, modelStub(name));
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function control(field: string, index = 0) {
  const element = document.querySelectorAll<ModelElement>(`[data-field="${field}"] .model-stub`)[
    index
  ];
  if (!element) throw new Error(`no search control for ${field}`);
  return element;
}

function clickButton(label: string) {
  const button = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === label,
  );
  if (!button) throw new Error(`no button ${label}`);
  button.click();
}

function lastListParams() {
  const calls = request.get.mock.calls.filter(([url]) => url === '/admin/gencheck/admin_role/list');
  return calls.at(-1)?.[1]?.params;
}

function role(id: string) {
  return {
    code: `role_${id}`,
    createdAt: '',
    createdBy: '',
    createdByName: '',
    id,
    name: `role ${id}`,
    sort: 1,
    status: 1,
    updatedAt: '',
    updatedBy: '',
    updatedByName: '',
  };
}

beforeEach(() => {
  request.get.mockResolvedValue({ items: [role('1'), role('2')], total: 25 });
  request.post.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('generated list page', () => {
  it('sends every query mode, the more filters and the created range to the list API', async () => {
    await mountPage();
    expect(lastListParams()).toEqual({ page: 1, pageSize: 10 });

    control('id').setValue(['11', '12']);
    control('name').setValue('ab');
    control('code').setValue(['c1', 'c2']);
    control('dataScope').setValue(3);
    control('validFrom').setValue(['2026-12-01 08:00:00', '2026-12-02 09:30:00']);
    control('status').setValue(2);
    control('sort', 0).setValue(1);
    control('sort', 1).setValue(9);
    control('remark').setValue('x');
    control('isBuiltin').setValue(false);
    control('birthday').setValue(['2000-01-01', '2000-12-31']);
    control('level').setValue([1, 2]);
    moreFilters.values['filter.createdBy'] = '7';
    moreFilters.values.createdFrom = '2026-11-01T00:00:00.000Z';
    moreFilters.values.createdTo = '2026-11-02T00:00:00.000Z';
    await flush();
    clickButton('common.search');
    await flush();

    expect(lastListParams()).toEqual({
      page: 1,
      pageSize: 10,
      id: ['11', '12'],
      name: 'ab',
      code: ['c1', 'c2'],
      dataScope: 3,
      // 时间区间按界面时区换算，终点加一秒（接口不包含终点）；日期区间的终点加一天。
      validFromFrom: parseInterfaceTime('2026-12-01 08:00:00').toISOString(),
      validFromTo: parseInterfaceTime('2026-12-02 09:30:01').toISOString(),
      status: 2,
      sortFrom: 1,
      sortTo: 9,
      remark: 'x',
      isBuiltin: false,
      birthdayFrom: '2000-01-01',
      birthdayTo: '2001-01-01',
      level: [1, 2],
      createdFrom: '2026-11-01T00:00:00.000Z',
      createdTo: '2026-11-02T00:00:00.000Z',
      filters: '{"createdBy":"7"}',
    });

    // 「更多筛选」面板里点查询同样按当前条件查第 1 页。
    moreFilters.search();
    await flush();
    expect(lastListParams()).toMatchObject({
      page: 1,
      isBuiltin: false,
      filters: '{"createdBy":"7"}',
    });

    clickButton('common.reset');
    await flush();
    expect(lastListParams()).toEqual({ page: 1, pageSize: 10 });
  });

  it('shows the server total and keeps the conditions when paging', async () => {
    await mountPage();
    expect(document.querySelector('.ant-pagination-total-text')?.textContent).toBe('25');
    control('code').setValue(['c1']);
    await flush();
    clickButton('common.search');
    await flush();
    document.querySelector<HTMLElement>('.ant-pagination-item-2')?.click();
    await flush();
    expect(lastListParams()).toEqual({ page: 2, pageSize: 10, code: ['c1'] });

    control('code').setValue(['not-submitted']);
    document.querySelector<HTMLInputElement>('.ant-table-tbody .ant-checkbox-input')!.click();
    await flush();
    const requests = request.get.mock.calls.length;
    clickButton('common.refresh');
    await flush();
    expect(request.get.mock.calls).toHaveLength(requests + 1);
    expect(lastListParams()).toEqual({ page: 2, pageSize: 10, code: ['c1'] });
    expect(document.querySelector('.ant-table-row-selected')).toBeNull();
  });

  it('sends the selected rows to the batch delete and status APIs', async () => {
    await mountPage();
    const selectAll = async () => {
      for (const checkbox of document.querySelectorAll<HTMLInputElement>(
        '.ant-table-tbody .ant-checkbox-input',
      )) {
        checkbox.click();
        await flush();
      }
    };

    await selectAll();
    batch.emit('enable');
    await flush();
    expect(request.post).toHaveBeenLastCalledWith('/admin/gencheck/admin_role/status', {
      ids: ['1', '2'],
      status: 1,
    });

    await selectAll();
    batch.emit('disable');
    await flush();
    expect(request.post).toHaveBeenLastCalledWith('/admin/gencheck/admin_role/status', {
      ids: ['1', '2'],
      status: 2,
    });

    await selectAll();
    batch.emit('delete');
    await flush();
    expect(request.post).toHaveBeenLastCalledWith('/admin/gencheck/admin_role/delete', {
      ids: ['1', '2'],
    });
    // 批量操作成功后重新查列表。
    expect(lastListParams()).toEqual({ page: 1, pageSize: 10 });
  });
});
