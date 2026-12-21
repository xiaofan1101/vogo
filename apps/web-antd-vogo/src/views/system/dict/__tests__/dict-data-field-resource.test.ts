import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DictData from '../data.vue';

const mocks = vi.hoisted(() => ({ fieldAccess: vi.fn(), list: vi.fn(), token: '' }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: mocks.token }) }));
// 字段权限用真实的 useFieldAccess，只替换取字段权限的接口。
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: mocks.fieldAccess }));
vi.mock('#/api/system/dict-data', () => ({
  deleteDictDataApi: vi.fn(),
  createDictDataApi: vi.fn(),
  updateDictDataApi: vi.fn(),
  getDictDataListApi: mocks.list,
  setDictDataStatusApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountDrawer(token: string) {
  // 每次换一个令牌，字段权限缓存按令牌重新读取。
  mocks.token = token;
  mocks.list.mockResolvedValue({
    items: [{ id: '1', isDefault: false, label: '男', sort: 1, status: 1, value: '1' }],
    total: 1,
  });
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(DictData, {
        dictType: 'sys_user_sex',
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

function statusSwitchLocked() {
  return document
    .querySelector('.ant-table-tbody .ant-switch')!
    .classList.contains('ant-switch-disabled');
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('dictionary item drawer', () => {
  it('checks dictionary item fields against the dictionary item resource', async () => {
    // 字典项状态只读、字典状态可改：抽屉里的状态开关跟字典项走，不能改。
    mocks.fieldAccess.mockResolvedValue({
      modes: { 'system:dict': { status: 'editable' }, 'system:dict-data': { status: 'readonly' } },
      routes: {},
    });
    await mountDrawer('token-a');
    expect(mocks.fieldAccess).toHaveBeenCalled();
    expect(statusSwitchLocked()).toBe(true);

    cleanup.splice(0).forEach((dispose) => dispose());
    // 反过来：字典状态只读不影响字典项。
    mocks.fieldAccess.mockResolvedValue({
      modes: { 'system:dict': { status: 'readonly' }, 'system:dict-data': { status: 'editable' } },
      routes: {},
    });
    await mountDrawer('token-b');
    expect(statusSwitchLocked()).toBe(false);
  });
});
