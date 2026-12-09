import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import RoleManagement from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/system/role', () => ({
  deleteRoleApi: vi.fn(),
  getRoleListApi: api.list,
  setRoleStatusApi: vi.fn(),
}));
// 声明事件，免得 @change 落到根元素上，被表格里冒泡上来的原生 change 事件触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));
vi.mock('../members.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RoleManagement) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function cellUnder(title: string) {
  const headers = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  expect(headers).toContain(title);
  const row = document.querySelector('.ant-table-tbody tr.ant-table-row');
  return row?.children[headers.indexOf(title)];
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('role list status column', () => {
  it('labels the column holding the status switch as status', async () => {
    api.list.mockResolvedValue({
      items: [{ code: 'ops', dataScope: 1, id: '40', name: '运维', sort: 1, status: 1 }],
      total: 1,
    });
    await mountPage();

    const cell = cellUnder('system.texts.status');
    expect(cell?.querySelector('.ant-switch.ant-switch-checked')).toBeInstanceOf(HTMLElement);
  });
});
