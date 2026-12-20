import type { Slots } from 'vue';

import type { RoleApi } from '#/api/system/role';

import { createApp, h, nextTick } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import RoleEdit from '../edit.vue';
import RoleManagement from '../index.vue';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
// 带参数的文案把参数值附在键后面，便于断言有效期的起止时间。
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('vue-router', () => ({ onBeforeRouteLeave: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/composables/use-field-access', () => ({
  refreshFieldAccess: vi.fn().mockResolvedValue(undefined),
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
// 页面监听 change 事件；不声明时会落到根元素上，被表格勾选框冒泡的原生 change 触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('../members.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mount(render: () => ReturnType<typeof h>) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
}

// 后端按 UTC 的 RFC 3339 返回有效期。
const VALID_FROM = '2026-12-01T00:00:00Z';
const VALID_UNTIL = '2026-12-31T15:59:59Z';
const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})$/;
const local = (value: string) => dayjs(value).format('YYYY-MM-DD HH:mm:ss');

const operator: RoleApi.Item = {
  code: 'operator',
  createdAt: '',
  createdBy: '',
  createdByName: '',
  dataScope: 4,
  fieldPermissions: [],
  id: '3',
  isBuiltin: false,
  name: '运营',
  remark: '',
  sort: 0,
  status: 1,
  updatedAt: '',
  updatedBy: '',
  updatedByName: '',
};

function workspaceOf(role: RoleApi.Item): RoleApi.Workspace {
  return {
    apis: [],
    canGrantAllData: true,
    catalogVersion: 'catalog-v1',
    departments: [{ assignable: true, id: '10', name: '研发部', pid: '0' }],
    fields: [],
    menuIds: [],
    menus: [],
    role,
    version: 'role-v1',
  };
}

async function mountWorkspace(role: RoleApi.Item) {
  mocks.get.mockResolvedValue(workspaceOf(role));
  mount(() => h(RoleEdit, { open: true, record: role }));
  await flush();
}

async function mountRoles(items: RoleApi.Item[]) {
  mocks.get.mockResolvedValue({ items, total: items.length });
  mount(() => h(RoleManagement));
  await flush();
}

function field(name: string) {
  return document.querySelector<HTMLElement>(`.role-basic [data-field="${name}"]`)!;
}

function validityInputs() {
  return [...field('validityRange').querySelectorAll<HTMLInputElement>('.ant-picker input')].map(
    (input) => input.value,
  );
}

// 范围选择器带时间：先点开始日期并确定，再点结束日期并确定。
async function pickValidity(start: string, end: string) {
  field('validityRange')
    .querySelector<HTMLInputElement>('.ant-picker input')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  for (const date of [start, end]) {
    document
      .querySelector<HTMLElement>(
        `.ant-picker-cell-in-view[title="${date}"] .ant-picker-cell-inner`,
      )!
      .click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-picker-ok button')!.click();
    await flush();
  }
}

async function saveWorkspace() {
  [...document.querySelectorAll<HTMLButtonElement>('.workspace-footer button')]
    .find((button) => button.textContent?.trim() === 'role-permissions.save')!
    .click();
  await flush();
  return mocks.post.mock.calls.find(([url]) => url === '/admin/role/permissions/update')?.[1];
}

function rowOf(name: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row')].find(
    (row) => row.textContent?.includes(name),
  )!;
}

function cellOf(name: string, title: string) {
  const header = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  return rowOf(name).children[header.indexOf(title)]!.textContent?.trim();
}

function rowButtons(name: string) {
  return [...rowOf(name).querySelectorAll('button')].map((button) => button.textContent?.trim());
}

beforeEach(() => {
  mocks.post.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('role validity', () => {
  it('edits the validity period of a role and clears it when made permanent', async () => {
    await mountWorkspace({ ...operator, validFrom: VALID_FROM, validUntil: VALID_UNTIL });
    expect(validityInputs()).toEqual([local(VALID_FROM), local(VALID_UNTIL)]);

    [...field('validityRange').querySelectorAll<HTMLElement>('.ant-segmented-item')]
      .find((item) => item.textContent?.trim() === 'system.texts.permanent')!
      .querySelector('input')!
      .dispatchEvent(new Event('change', { bubbles: true }));
    await flush();
    expect(validityInputs()).toEqual([]);
    [...document.querySelectorAll<HTMLButtonElement>('.workspace-footer button')]
      .find((button) => button.textContent?.trim() === 'role-permissions.save')!
      .click();
    await flush();

    expect(mocks.post).toHaveBeenCalledWith(
      '/admin/role/permissions/update',
      expect.objectContaining({ code: 'operator', id: '3' }),
    );
    const [, saved] = mocks.post.mock.calls.find(
      ([url]) => url === '/admin/role/permissions/update',
    )!;
    expect(saved.validFrom).toBeUndefined();
    expect(saved.validUntil).toBeUndefined();
  });

  it('saves the picked validity period with its time zone offset', async () => {
    await mountWorkspace({ ...operator, validFrom: VALID_FROM, validUntil: VALID_UNTIL });

    await pickValidity('2026-12-10', '2026-12-20');
    const shown = validityInputs();
    const saved = await saveWorkspace();

    expect(shown[0]!.startsWith('2026-12-10 ')).toBe(true);
    expect(shown[1]!.startsWith('2026-12-20 ')).toBe(true);
    // 后端把不带时区的时间按服务器时区解释，浏览器与服务器时区不同时会差几个小时。
    expect([saved.validFrom, saved.validUntil]).toEqual([
      expect.stringMatching(RFC3339_WITH_OFFSET),
      expect.stringMatching(RFC3339_WITH_OFFSET),
    ]);
    expect([local(saved.validFrom), local(saved.validUntil)]).toEqual(shown);
  });

  it('lists each role as permanent or with its validity period', async () => {
    await mountRoles([operator, { ...operator, id: '4', name: '审计', validFrom: VALID_FROM }]);
    expect(cellOf('运营', 'listFilter.fields.validUntil')).toBe('system.texts.permanent');
    expect(cellOf('审计', 'listFilter.fields.validFrom')).toBe(formatDateTime(VALID_FROM));
    expect(cellOf('审计', 'listFilter.fields.validUntil')).toBe('system.texts.permanent');
  });

  it('keeps built-in roles enabled, permanent and undeletable', async () => {
    const admin = { ...operator, code: 'admin', id: '2', isBuiltin: true, name: '管理员' };
    await mountRoles([admin, operator]);
    expect(rowOf('管理员').textContent).toContain('system.texts.builtInRole');
    expect(rowButtons('管理员')).not.toContain('system.texts.delete');
    rowOf('运营').querySelector<HTMLButtonElement>('[aria-haspopup=menu]')!.click();
    await flush();
    expect(document.querySelector('.ant-dropdown-menu')?.textContent).toContain(
      'system.texts.delete',
    );
    const locked = (name: string) => ({
      checkbox: rowOf(name).querySelector<HTMLInputElement>('.ant-checkbox-input')!.disabled,
      status: rowOf(name).querySelector('.ant-switch')!.classList.contains('ant-switch-disabled'),
    });
    expect(locked('管理员')).toEqual({ checkbox: true, status: true });
    expect(locked('运营')).toEqual({ checkbox: false, status: false });

    cleanup.splice(0).forEach((dispose) => dispose());
    await mountWorkspace(admin);
    expect(field('code').querySelector('input')!.disabled).toBe(true);
    expect(field('status').querySelector('.ant-select-disabled')).not.toBeNull();
    expect(field('validityRange').querySelector('.ant-segmented-disabled')).not.toBeNull();
    // 名称、排序、备注仍可修改。
    expect(field('name').querySelector('input')!.disabled).toBe(false);
  });

  it('shows the super administrator role as protected with its data scope fixed', async () => {
    await mountWorkspace({
      ...operator,
      code: 'superadmin',
      dataScope: 1,
      id: '1',
      isBuiltin: true,
      name: '超级管理员',
    });
    expect(document.querySelector('.workspace-description')?.textContent).toContain(
      'role-permissions.protectedRole',
    );
    [...document.querySelectorAll<HTMLButtonElement>('.workspace-tabs button')]
      .find((button) => button.textContent?.trim() === 'role-permissions.data')!
      .click();
    await vi.waitFor(() =>
      expect(document.querySelectorAll('.scope-options button').length).toBeGreaterThan(0),
    );
    const scopes = [...document.querySelectorAll<HTMLButtonElement>('.scope-options button')];
    expect(scopes.every((button) => button.disabled)).toBe(true);
  });
});
