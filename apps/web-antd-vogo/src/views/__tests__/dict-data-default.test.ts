import { createApp, h, nextTick, reactive, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DictDataEdit from '../system/dict/data-edit.vue';
import DictData from '../system/dict/data.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, mode: () => 'editable' }),
}));
vi.mock('#/api/system/dict-data', () => ({
  deleteDictDataApi: vi.fn(),
  editDictDataApi: api.edit,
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

// 弹窗在 open 由关到开时才加载数据，与页面里的用法一致。
async function mountOpened(component: any, props: Record<string, unknown>) {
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

const item = {
  createdAt: '',
  createdBy: '',
  createdByName: '',
  cssClass: '',
  dictType: 'sys_user_sex',
  id: '1',
  isDefault: true,
  label: '男',
  listClass: '',
  remark: '',
  sort: 1,
  status: 1,
  updatedAt: '',
  updatedBy: '',
  updatedByName: '',
  value: '1',
};

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('dict data default flag', () => {
  it('shows the server boolean default flag', async () => {
    api.list.mockResolvedValue({ items: [item], total: 1 });
    await mountOpened(DictData, { dictType: 'sys_user_sex' });
    const cells = [...document.querySelectorAll('.ant-table-tbody .ant-tag')].map((tag) =>
      tag.textContent?.trim(),
    );
    expect(cells).toContain('system.texts.yes');
  });

  it('keeps the default flag as a boolean when editing', async () => {
    api.edit.mockResolvedValue({});
    await mountOpened(DictDataEdit, { dictType: 'sys_user_sex', record: item });
    expect(document.body.textContent).toContain('system.texts.yes');
    [...document.querySelectorAll<HTMLButtonElement>('.ant-modal-footer button')].at(-1)!.click();
    await flush();
    expect(api.edit).toHaveBeenCalledWith(expect.objectContaining({ isDefault: true }));
  });
});

describe('dict data drawer reuse', () => {
  // 抽屉在字典之间复用，上一个字典里勾选的字典项不能带到下一个字典的批量操作里。
  it('clears the batch selection when opened for another dictionary', async () => {
    api.list.mockResolvedValue({ items: [item], total: 1 });
    const state = reactive({ dictType: 'sys_user_sex', open: false });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({
      render: () =>
        h(DictData, {
          dictType: state.dictType,
          'onUpdate:open': (value: boolean) => (state.open = value),
          open: state.open,
        }),
    });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    state.open = true;
    await flush();
    document.querySelector<HTMLInputElement>('.ant-table-tbody .ant-checkbox-input')!.click();
    await flush();
    expect(document.querySelectorAll('.ant-table-tbody .ant-checkbox-checked')).toHaveLength(1);

    state.open = false;
    await flush();
    state.dictType = 'sys_other';
    state.open = true;
    await flush();
    expect(document.querySelectorAll('.ant-table-tbody .ant-checkbox-checked')).toHaveLength(0);
  });
});
