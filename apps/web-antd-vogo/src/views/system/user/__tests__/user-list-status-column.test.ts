import type { Slots } from 'vue';

import { computed, createApp, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerResizableTable } from '#/components/resizable-table';

import UserManagement from '../index.vue';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
vi.mock('#/locales', () => ({ $t: (key: string) => (key === 'core.list.separator' ? '、' : key) }));
vi.mock('#/components/resizable-table/table-export-button.vue', () => ({
  default: { render: () => null },
}));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, ready: computed(() => true) }),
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
vi.mock('../detail.vue', () => ({ default: { render: () => null } }));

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
  const app = createApp({ render: () => h(UserManagement) });
  app.use(Antd);
  registerResizableTable(app);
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

describe('user list columns', () => {
  it('reserves room for a login and the platform badge in the same fixed column', async () => {
    mocks.get.mockImplementation(async (url: string) =>
      url === '/admin/user/list'
        ? {
            items: [{ id: '1', isPlatformSuperAdmin: true, status: 1, username: 'admin' }],
            total: 1,
          }
        : [],
    );
    await mountPage();

    const cell = cellUnder('system.texts.username') as HTMLTableCellElement;
    expect(cell.querySelector('[title="admin"]')?.textContent).toBe('admin');
    expect(cell.querySelector('.ant-tag')?.textContent).toBe(
      'system.texts.platformSuperAdministrator',
    );
    const column = cell.closest('table')!.querySelectorAll('colgroup col')[
      cell.cellIndex
    ] as HTMLElement;
    expect(Number.parseFloat(column.style.width)).toBeGreaterThanOrEqual(220);
  });

  it('shows every assigned post and role on hover without shortening the underlying text', async () => {
    const postNames = ['平台测试-运维工程师', '开发工程师'];
    const roleNames = ['平台测试-本部门及下级', '平台测试-运营负责人'];
    mocks.get.mockImplementation(async (url: string) =>
      url === '/admin/user/list'
        ? { items: [{ id: '5', postNames, roleNames, status: 1, username: 'alice' }], total: 1 }
        : [],
    );
    await mountPage();

    const posts = cellUnder('system.texts.post');
    const roles = cellUnder('system.texts.role');
    expect(posts?.querySelector('[title]')?.getAttribute('title')).toBe(postNames.join('、'));
    expect(posts?.textContent).toContain(postNames.join('、'));
    expect(roles?.querySelector('[title]')?.getAttribute('title')).toBe(roleNames.join('、'));
    expect([...roles!.querySelectorAll('.ant-tag')].map((tag) => tag.textContent)).toEqual(
      roleNames,
    );
  });

  it('labels the column holding the status switch as status', async () => {
    const responses: Record<string, unknown> = {
      '/admin/dept/list': [],
      '/admin/user/list': {
        items: [{ deptId: '0', id: '5', roleIds: [], status: 1, username: 'alice' }],
        searchableFields: [],
        total: 1,
      },
    };
    mocks.get.mockImplementation(async (url: string) => responses[url] ?? { items: [], total: 0 });
    await mountPage();

    const cell = cellUnder('system.texts.status');
    expect(cell?.querySelector('.ant-switch.ant-switch-checked')).toBeInstanceOf(HTMLElement);
  });
});
