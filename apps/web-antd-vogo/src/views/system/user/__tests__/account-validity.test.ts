import type { Slots } from 'vue';

import type { UserApi } from '#/api/system/user';

import { computed, createApp, h, nextTick, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd, { message } from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserEdit from '../edit.vue';
import UserManagement from '../index.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), list: vi.fn(), hidden: new Set<string>() }));
// 带参数的文案把参数值附在键后面，便于断言有效期的起止时间。
vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/api/system/user', () => ({
  deleteUserApi: vi.fn(),
  createUserApi: api.edit,
  updateUserApi: api.edit,
  getUserListApi: api.list,
  importUsersApi: vi.fn(),
  lockUserApi: vi.fn(),
  resetUserPasswordApi: vi.fn(),
  setUserDeptApi: vi.fn(),
  setUserStatusApi: vi.fn(),
  unlockUserApi: vi.fn(),
}));
vi.mock('#/api/system/user-mfa', () => ({ resetUserMfaApi: vi.fn() }));
vi.mock('#/api/system/dept', () => ({ getDeptListApi: vi.fn() }));
vi.mock('#/api/system/post', () => ({ getPostListApi: vi.fn() }));
vi.mock('#/api/system/role', () => ({ addRoleMembersApi: vi.fn(), getRoleListApi: vi.fn() }));
vi.mock('#/api/system/operations', () => ({ createExportTaskApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn().mockResolvedValue({ items: {} }),
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({
    canEdit: () => true,
    canView: (key: string) => !api.hidden.has(key),
    ready: computed(() => true),
  }),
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

// 抽屉在 open 由关到开时才按记录重置表单，与页面里的用法一致。
async function mountEdit(record?: Partial<UserApi.Item>) {
  const open = ref(false);
  mount(() =>
    h(UserEdit, {
      'onUpdate:open': (value: boolean) => (open.value = value),
      open: open.value,
      record: record as undefined | UserApi.Item,
    }),
  );
  open.value = true;
  await flush();
}

function validityInputs() {
  return [
    ...document.querySelectorAll<HTMLInputElement>(
      '[data-field="validityRange"] .ant-picker input',
    ),
  ].map((input) => input.value);
}

async function chooseValidityMode(label: string) {
  const option = [
    ...document.querySelectorAll<HTMLElement>('[data-field="validityRange"] .ant-segmented-item'),
  ].find((item) => item.textContent?.trim() === label)!;
  option.querySelector('input')!.dispatchEvent(new Event('change', { bubbles: true }));
  await flush();
}

// 范围选择器带时间：先点开始日期并确定，再点结束日期并确定。
async function pickValidity(start: string, end: string) {
  document
    .querySelector<HTMLInputElement>('[data-field="validityRange"] .ant-picker input')!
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

async function submitEdit() {
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
}

// 后端按 UTC 的 RFC 3339 返回有效期。
const VALID_FROM = '2026-12-01T00:00:00Z';
const VALID_UNTIL = '2026-12-31T15:59:59Z';
const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})$/;
const local = (value: string) => dayjs(value).format('YYYY-MM-DD HH:mm:ss');

const account = {
  deptId: '0',
  id: '5',
  roleIds: [],
  status: 1,
  username: 'alice',
} satisfies Partial<UserApi.Item>;

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  api.hidden.clear();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('user drawer', () => {
  it('requires an initial password and updates the review without exposing it', async () => {
    await mountEdit();
    const fill = async (name: string, value: string) => {
      const input = document.querySelector<HTMLInputElement>(
        `.ant-drawer input[placeholder="system.texts.${name}"]`,
      )!;
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await flush();
    };
    await fill('enterAUsername', 'chen.yu');
    await submitEdit();
    expect(api.edit).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-form-item-explain-error')?.textContent).toContain(
      'system.texts.enterAPassword',
    );
    await fill('enterAPassword', 'dummy-secret');
    await fill('enterAName', 'Chen');
    const review = document.querySelector('.user-review')!;
    expect(review.textContent).toContain('chen.yu');
    expect(review.textContent).toContain('Chen');
    expect(review.textContent).not.toContain('dummy-secret');
    expect(review.textContent).toContain('system.texts.permanent');
    await chooseValidityMode('system.texts.customValidityPeriod');
    expect(review.textContent).not.toContain('system.texts.permanent');
    await chooseValidityMode('system.texts.permanent');
    await submitEdit();
    expect(api.edit).toHaveBeenCalledOnce();
  });

  it('keeps the drawer open and prevents duplicate submissions while saving', async () => {
    let finish!: () => void;
    api.edit.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finish = resolve;
      }),
    );
    await mountEdit(account);
    await submitEdit();
    const buttons = [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer-footer button')];
    expect(buttons).toHaveLength(2);
    for (const button of buttons) {
      expect(button.disabled).toBe(true);
      button.click();
    }
    expect(api.edit).toHaveBeenCalledOnce();
    expect(document.querySelector('.ant-drawer-open')).not.toBeNull();
    finish();
    await flush();
    expect(document.querySelector('.ant-drawer-open')).toBeNull();
  });

  it('omits hidden fields and related headings from the review and more settings', async () => {
    for (const key of ['realName', 'validityRange', 'sort', 'remark']) api.hidden.add(key);
    await mountEdit({ ...account, realName: 'Private Name', validFrom: VALID_FROM });
    const review = document.querySelector('.user-review')!;
    expect(review.textContent).toContain(account.username);
    expect(review.textContent).not.toContain('Private Name');
    expect(review.textContent).not.toContain(local(VALID_FROM));
    expect(document.querySelector('.ant-drawer-body')?.textContent).not.toContain(
      'formLayout.more',
    );
  });
});

describe('account validity', () => {
  it('edits the validity period of an account and clears it when made permanent', async () => {
    api.edit.mockResolvedValue({});
    await mountEdit({ ...account, validFrom: VALID_FROM, validUntil: VALID_UNTIL });
    expect(validityInputs()).toEqual([local(VALID_FROM), local(VALID_UNTIL)]);

    await chooseValidityMode('system.texts.permanent');
    expect(validityInputs()).toEqual([]);
    await submitEdit();

    expect(api.edit).toHaveBeenCalledOnce();
    const saved = api.edit.mock.calls[0]![0] as UserApi.EditParams;
    expect(saved.validFrom).toBeUndefined();
    expect(saved.validUntil).toBeUndefined();
  });

  it('saves the picked validity period with its time zone offset', async () => {
    api.edit.mockResolvedValue({});
    await mountEdit({ ...account, validFrom: VALID_FROM, validUntil: VALID_UNTIL });

    await pickValidity('2026-12-10', '2026-12-20');
    const shown = validityInputs();
    await submitEdit();

    expect(shown[0]!.startsWith('2026-12-10 ')).toBe(true);
    expect(shown[1]!.startsWith('2026-12-20 ')).toBe(true);
    const saved = api.edit.mock.calls[0]![0] as UserApi.EditParams;
    // 后端把不带时区的时间按服务器时区解释，浏览器与服务器时区不同时会差几个小时。
    expect([saved.validFrom, saved.validUntil]).toEqual([
      expect.stringMatching(RFC3339_WITH_OFFSET),
      expect.stringMatching(RFC3339_WITH_OFFSET),
    ]);
    expect([local(saved.validFrom!), local(saved.validUntil!)]).toEqual(shown);
  });

  it('asks for a start or end time before saving a limited validity period', async () => {
    const warning = vi.spyOn(message, 'warning').mockReturnValue(vi.fn() as never);
    await mountEdit(account);
    expect(validityInputs()).toEqual([]);

    await chooseValidityMode('system.texts.customValidityPeriod');
    expect(validityInputs()).toEqual(['', '']);
    await submitEdit();

    expect(api.edit).not.toHaveBeenCalled();
    expect(warning).toHaveBeenCalledWith(
      'system.texts.setAtLeastAnEffectiveTimeOrAnExpirationTime',
    );
  });

  it('lists each account as permanent or with its validity period', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...account, id: '5', username: 'alice' },
        { ...account, id: '6', username: 'bob', validUntil: VALID_UNTIL },
      ],
      searchableFields: [],
      total: 2,
    });
    mount(() => h(UserManagement));
    await flush();

    const header = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
      cell.textContent?.trim(),
    );
    const rows = [...document.querySelectorAll('.ant-table-tbody tr.ant-table-row')];
    const values = (title: string) =>
      rows.map((row) => row.children[header.indexOf(title)]?.textContent?.trim());
    expect(values('listFilter.fields.validFrom')).toEqual([
      'system.texts.unlimited',
      'system.texts.unlimited',
    ]);
    expect(values('listFilter.fields.validUntil')).toEqual([
      'system.texts.permanent',
      formatDateTime(VALID_UNTIL),
    ]);
  });
});
