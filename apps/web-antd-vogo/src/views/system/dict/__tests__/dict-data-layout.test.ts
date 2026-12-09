import type { Component } from 'vue';

import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DictDataEdit from '../data-edit.vue';
import DictData from '../data.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, mode: () => 'editable' }),
}));
vi.mock('#/api/system/dict-data', () => ({
  deleteDictDataApi: vi.fn(),
  editDictDataApi: vi.fn(),
  getDictDataListApi: api.list,
  setDictDataStatusApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 抽屉和弹窗在 open 由关到开时才加载数据，与页面里的用法一致。
async function mountOpened(component: Component, props: Record<string, unknown>) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(component, {
        ...props,
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
      }),
  });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('dictionary data layout', () => {
  it('keeps drawer table columns readable at desktop and narrow widths', async () => {
    api.list.mockResolvedValue({
      items: [{ id: '1', isDefault: false, label: '男', sort: 1, status: 1, value: '1' }],
      total: 1,
    });
    await mountOpened(DictData, { dictType: 'sys_user_sex' });

    // 标签和值固定 160px、超长省略；表格按内容撑开，窄屏时横向滚动而不是挤压列。
    const headers = [...document.querySelectorAll('.ant-table-thead th')];
    const titles = headers.map((cell) => cell.textContent?.trim());
    const widths = [...document.querySelectorAll<HTMLElement>('.ant-table colgroup col')].map(
      (col) => col.style.width,
    );
    for (const title of ['system.texts.dictionaryLabel', 'system.texts.dictionaryValue']) {
      const column = titles.indexOf(title);
      expect(widths[column]).toBe('160px');
      expect(headers[column]!.classList).toContain('ant-table-cell-ellipsis');
    }
    const table = document.querySelector<HTMLElement>('.ant-table table')!;
    expect(table.style.width).toBe('max-content');
    expect(table.style.minWidth).toBe('100%');
    // 搜索表单放在列表工具栏里，窄屏下的换行规则挂在 dict-data-search 上。
    expect(
      document.querySelector('.list-page-toolbar .dict-data-search.ant-form-inline'),
    ).not.toBeNull();

    // happy-dom 不支持 CSS min()，渲染后会丢掉抽屉宽度，只能检查模板里的写法。
    const source = readFileSync(
      join(dirname(fileURLToPath(import.meta.url)), '../data.vue'),
      'utf8',
    );
    expect(source).toContain('width="min(1100px, 96vw)"');
  });

  it('uses a responsive edit form instead of fixed label columns', async () => {
    await mountOpened(DictDataEdit, { dictType: 'sys_user_sex' });

    expect(document.querySelector<HTMLElement>('.ant-modal')!.style.width).toBe('600px');
    // 桌面上标签占 5 栏、输入占 19 栏；窄屏时标签和输入各占整行，上下排列。
    const labels = [...document.querySelectorAll('.ant-modal .ant-form-item-label')];
    const controls = [...document.querySelectorAll('.ant-modal .ant-form-item-control')];
    expect(labels.length).toBeGreaterThan(0);
    expect(controls).toHaveLength(labels.length);
    for (const label of labels) expect(label.className).toMatch(/ant-col-xs-24 ant-col-sm-5\b/);
    for (const control of controls)
      expect(control.className).toMatch(/ant-col-xs-24 ant-col-sm-19\b/);
  });
});
