import type { Component } from 'vue';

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
  createDictDataApi: vi.fn(),
  updateDictDataApi: vi.fn(),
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

// 列表和编辑抽屉在 open 由关到开时才加载数据，与页面里的用法一致。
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
  });

  it('opens a separate edit drawer with vertically labeled controls and a fixed submit action', async () => {
    await mountOpened(DictDataEdit, { dictType: 'sys_user_sex' });

    const drawer = document.querySelector('.ant-drawer-open')!;
    const fields = drawer.querySelectorAll('.ant-form-vertical .ant-form-item');
    expect(fields.length).toBeGreaterThan(0);
    for (const field of fields) {
      expect(field.querySelector('.ant-form-item-label')).not.toBeNull();
      expect(field.querySelector('.ant-form-item-control')).not.toBeNull();
    }
    expect(drawer.querySelector('.ant-drawer-footer .ant-btn-primary')).not.toBeNull();
  });
});
