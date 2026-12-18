import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { registerResizableTable } from '#/components/resizable-table';
import { currentPageRows } from '#/components/resizable-table/export-page';

import MemberList from '../index.vue';

const api = vi.hoisted(() => ({
  createExport: vi.fn(),
  fields: vi.fn(),
  import: vi.fn(),
  list: vi.fn(),
  push: vi.fn(),
  success: vi.fn(),
  warning: vi.fn(),
}));

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: defineComponent({ render: () => h('i') }) }));
vi.mock('@vben/stores', () => ({
  useAccessStore: () => ({ accessToken: 'member-list' }),
  useUserStore: () => ({ userInfo: { localPassword: true } }),
}));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: api.fields }));
vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/api/member/member', () => ({
  deleteMemberApi: vi.fn(),
  getMemberGroupListApi: vi.fn(async () => ({ items: [], total: 0 })),
  getMemberLevelListApi: vi.fn(async () => ({ items: [], total: 0 })),
  getMemberListApi: api.list,
  importMembersApi: api.import,
  resetMemberMfaApi: vi.fn(),
  setMemberStatusApi: vi.fn(),
}));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: vi.fn().mockResolvedValue({ total: 5, confirmRequired: false }),
  createExportTaskApi: api.createExport,
}));
vi.mock('#/api/system/deleted-data', () => ({}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
// 会员编辑、积分、余额等弹窗另有测试，这里只需要页面能调用它们的 open。
const dialog = vi.hoisted(() => async () => {
  const vue = await import('vue');
  return {
    default: vue.defineComponent({
      setup: (_, { expose }) => {
        expose({ open: () => {} });
        return () => null;
      },
    }),
  };
});
vi.mock('../components/balance-dialog.vue', dialog);
vi.mock('../components/group-dialog.vue', dialog);
vi.mock('../components/member-editor.vue', dialog);
vi.mock('../components/password-dialog.vue', dialog);
vi.mock('../components/points-dialog.vue', dialog);
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>();
  return {
    ...actual,
    message: { ...actual.message, success: api.success },
    Modal: Object.assign({}, actual.Modal, { warning: api.warning }),
  };
});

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
  const app = createApp({ render: () => h(MemberList) });
  app.use(Antd);
  registerResizableTable(app);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

async function chooseCsv(host: HTMLElement, file: File) {
  const input = host.querySelector<HTMLInputElement>('.ant-upload input[type="file"]')!;
  expect(input.accept).toBe('.csv,text/csv');
  Object.defineProperty(input, 'files', { configurable: true, value: [file] });
  input.dispatchEvent(new Event('change'));
  await flush();
}

function buttonOf(host: HTMLElement, text: string) {
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === text,
  )!;
}

beforeEach(() => {
  api.fields.mockResolvedValue({ modes: {}, routes: {} });
  api.list.mockResolvedValue({ items: [], searchableFields: [], total: 0 });
  api.createExport.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('member list columns', () => {
  const member = {
    id: '910',
    userId: 'vd050001',
    username: 'vd_member_vip',
    nickname: 'nickname',
    realName: 'real name',
    phone: '19900500001',
    email: 'vd_member_vip@example.com',
    emailVerified: false,
    status: 1,
  };

  it('exports seven distinct identity and contact fields and distinguishes missing email', async () => {
    api.list.mockResolvedValue({
      items: [
        member,
        { ...member, id: '2', email: '' },
        { ...member, id: '3', emailVerified: true },
      ],
      total: 3,
    });
    const host = await mountPage();
    const [header, first, absent, verified] = currentPageRows(host, []);
    expect(header?.slice(0, 7)).toEqual([
      'member.list.username',
      'member.list.userId',
      'member.list.nickname',
      'member.list.realName',
      'member.list.phone',
      'member.list.email',
      'listColumns.emailVerification',
    ]);
    expect(first?.slice(0, 7)).toEqual([
      member.username,
      member.userId,
      member.nickname,
      member.realName,
      member.phone,
      member.email,
      'member.list.emailUnverified',
    ]);
    expect(absent?.slice(5, 7)).toEqual(['—', '—']);
    expect(verified?.[6]).toBe('member.list.emailVerified');
  });

  it('omits restricted fields and the email verification column from the page and its export', async () => {
    api.fields.mockResolvedValue({
      modes: { 'member:tenant-member': { email: 'hidden', realName: 'hidden' } },
      routes: {},
    });
    api.list.mockResolvedValue({ items: [member], total: 1 });
    const host = await mountPage();
    const [header, first] = currentPageRows(host, []);
    expect(first).toContain(member.phone);
    expect(first).toContain(member.nickname);
    expect(header).not.toContain('listColumns.emailVerification');
    expect(header).not.toContain('member.list.email');
    expect(header).not.toContain('member.list.realName');
    expect(host.textContent).not.toContain(member.email);
    expect(host.textContent).not.toContain(member.realName);
    expect(host.textContent).not.toContain('member.list.emailUnverified');
  });
});

describe('member CSV import and async export', () => {
  it('imports members from a CSV file and reloads the list', async () => {
    api.import.mockResolvedValue({ errors: [], failed: 0, imported: 2 });
    const host = await mountPage();
    const csv = new File(['username\nalice\nbob\n'], 'members.csv', { type: 'text/csv' });

    await chooseCsv(host, csv);

    expect(api.import).toHaveBeenCalledWith(csv);
    expect(api.success).toHaveBeenCalledWith('member.list.importSuccess:{"count":2}');
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('lists the rows that failed to import', async () => {
    api.import.mockResolvedValue({ errors: ['row 3: duplicate username'], failed: 1, imported: 1 });
    const host = await mountPage();

    await chooseCsv(host, new File(['username\n'], 'members.csv', { type: 'text/csv' }));

    expect(api.warning).toHaveBeenCalledWith({
      content: 'row 3: duplicate username',
      title: 'member.list.importComplete:{"failed":1,"success":1}',
    });
  });

  it('exports the filtered members as a background task', async () => {
    const host = await mountPage();
    const keyword = host.querySelector<HTMLInputElement>('[data-field="keyword"] input')!;
    keyword.value = 'alice';
    keyword.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();

    buttonOf(host, 'common.search').click();
    await flush();
    buttonOf(host, 'operations.common.export').click();
    await flush();

    await vi.waitFor(() => {
      const filtered = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
        (x) => x.textContent?.includes('operations.common.exportFiltered'),
      );
      expect(filtered).toBeDefined();
      filtered!.click();
    });
    await vi.waitFor(() => expect(api.createExport).toHaveBeenCalled());
    expect(api.createExport).toHaveBeenCalledWith(
      'member',
      expect.objectContaining({ keyword: 'alice' }),
      false,
    );
    expect(api.push).toHaveBeenCalledWith('/system/export-task');
  });
});
