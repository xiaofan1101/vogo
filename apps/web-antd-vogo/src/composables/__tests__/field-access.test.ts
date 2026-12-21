import type { RenderFunction } from 'vue';

import type { FieldAccess } from '#/api/core/field-access';

import { createApp, h, nextTick, resolveComponent } from 'vue';

import { Input } from 'ant-design-vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';

import { fieldAwarePayload, refreshFieldAccess, useFieldAccess } from '../use-field-access';

const mocks = vi.hoisted(() => ({ store: { browserSession: 'fixture' }, load: vi.fn() }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => mocks.store }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: mocks.load }));

const contract: FieldAccess = {
  modes: {
    'system:user': {
      phone: 'hidden',
      realName: 'readonly',
      gender: 'editable',
      'profile.note': 'readonly',
      'contacts.phone': 'hidden',
    },
    'member:tenant-member': { phone: 'editable' },
    'job-center:execution': { successShards: 'hidden' },
  },
  routes: {
    'POST /admin/user/update': {
      resource: 'system:user',
      inputs: {
        phone: 'system:user.phone',
        realName: 'system:user.realName',
        'profile.note': 'system:user.profile.note',
        'contacts[].phone': 'system:user.contacts.phone',
      },
      queries: {},
    },
  },
};
beforeEach(() => {
  mocks.store.browserSession += 'x';
  mocks.load.mockReset().mockResolvedValue(contract);
});

function createAccessApp(
  resource: string,
  setup: (access: ReturnType<typeof useFieldAccess>) => RenderFunction,
) {
  return createApp({ setup: () => setup(useFieldAccess(resource)) });
}

function mountAccess(resource: string) {
  let access: ReturnType<typeof useFieldAccess>;
  const app = createAccessApp(resource, (current) => {
    access = current;
    return () => h('div');
  });
  app.mount(document.createElement('div'));
  return { access: access!, app };
}

describe('effective field permissions', () => {
  it.each(['a-form-item', 'AFormItem'])(
    'respects field permissions in globally registered %s controls',
    async (tag) => {
      await refreshFieldAccess();
      const element = document.createElement('div');
      document.body.append(element);
      const app = createAccessApp('system:user', () => {
        const Item = resolveComponent(tag);
        return () =>
          h(
            resolveComponent('a-form'),
            { model: { phone: 'private', realName: 'shown', gender: 0 } },
            {
              default: () => [
                ...['phone', 'realName', 'gender'].map((name) =>
                  h(Item, { name }, { default: () => h(Input, { 'data-testid': name }) }),
                ),
                h(Item, { 'data-field': 'realName', 'data-field-query': '' }, () =>
                  h(Input, { 'data-testid': 'query' }),
                ),
                h(Item, { 'data-field': 'phone', 'data-field-query': '' }, () =>
                  h(Input, { 'data-testid': 'hidden-query' }),
                ),
              ],
            },
          );
      });
      registerAntdComponents(app);
      try {
        app.mount(element);
        await nextTick();
        expect(element.querySelector('[data-testid="phone"]')).toBeNull();
        expect(element.querySelector<HTMLInputElement>('[data-testid="realName"]')?.disabled).toBe(
          true,
        );
        expect(element.querySelector<HTMLInputElement>('[data-testid="gender"]')?.disabled).toBe(
          false,
        );
        expect(element.querySelector<HTMLInputElement>('[data-testid="query"]')?.disabled).toBe(
          false,
        );
        expect(element.querySelector('[data-testid="hidden-query"]')).toBeNull();
      } finally {
        app.unmount();
        element.remove();
      }
    },
  );
  it('hides restricted columns in every table, which still has resizable columns', async () => {
    await refreshFieldAccess();
    // 页面里写 <a-table> 或 ATable 都要按字段权限去掉隐藏的列。
    for (const name of ['a-table', 'ATable']) {
      const element = document.createElement('div');
      document.body.append(element);
      const app = createAccessApp('system:user', () => {
        const Table = resolveComponent(name);
        return () =>
          h(Table, {
            columns: [
              { dataIndex: 'username', title: 'username', width: 120 },
              { dataIndex: 'phone', title: 'phone', width: 140 },
              { key: 'action', title: 'action', width: 90 },
            ],
            dataSource: [{ key: '1', username: 'Alice', phone: 'private-phone' }],
            pagination: false,
          });
      });
      registerAntdComponents(app);
      try {
        app.mount(element);
        await nextTick();
        expect([...element.querySelectorAll('th')].map((cell) => cell.textContent)).toEqual([
          'username',
          'action',
        ]);
        expect(element.querySelectorAll('.ant-table-resize-handle')).toHaveLength(1);
        expect(element.querySelector<HTMLTableElement>('table')?.style.width).toBe('210px');
        expect(element.querySelector('tbody')?.textContent).toContain('Alice');
        expect(element.innerHTML).not.toContain('private-phone');
      } finally {
        app.unmount();
        element.remove();
      }
    }
  });
  it('omits restricted values including nested arrays without mutating the form draft', async () => {
    await refreshFieldAccess();
    const draft = {
      id: '9007199254740993',
      phone: 'private',
      realName: 'visible',
      gender: 0,
      profile: { note: 'readonly', city: 'A' },
      contacts: [{ phone: 'hidden', name: 'Contact' }],
    };
    expect(fieldAwarePayload('post', '/admin/user/update', draft)).toEqual({
      id: draft.id,
      gender: 0,
      profile: { city: 'A' },
      contacts: [{ name: 'Contact' }],
    });
    expect(draft.phone).toBe('private');
    expect(draft.profile.note).toBe('readonly');
    expect(draft.contacts[0]?.phone).toBe('hidden');
    expect(fieldAwarePayload('post', '/admin/member/update', draft)).toBe(draft);
  });

  it('uses resource-specific visibility and distinguishes readonly from hidden controls', async () => {
    await refreshFieldAccess();
    const { access, app } = mountAccess('system:user');
    await nextTick();
    expect(access.canView('phone')).toBe(false);
    expect(access.canView('realName')).toBe(true);
    expect(access.canEdit('realName')).toBe(false);
    expect(access.canView('phone', 'member:tenant-member')).toBe(true);
    expect(access.canEdit(['profile', 'note'])).toBe(false);
    app.unmount();
  });

  // 「已完成分片」由成功、失败分片数相加得到；任一来源字段隐藏时后端不返回它，这一列也要隐藏，不能显示 NaN。
  it('hides a derived column when any of its source fields is hidden', async () => {
    await refreshFieldAccess();
    const { access, app } = mountAccess('job-center:execution');
    await nextTick();
    expect(access.canView('completedShards')).toBe(false);
    expect(access.canView('totalShards')).toBe(true);
    app.unmount();
  });

  it('discards a previous account response that finishes after the current account', async () => {
    let finishOld: (value: FieldAccess) => void = () => {};
    mocks.load.mockImplementationOnce(
      () =>
        new Promise<FieldAccess>((resolve) => {
          finishOld = resolve;
        }),
    );
    const old = refreshFieldAccess();
    mocks.store.browserSession += 'new-account';
    await refreshFieldAccess();
    finishOld({ modes: {}, routes: {} });
    await old;
    expect(fieldAwarePayload('post', '/admin/user/update', { phone: 'private' })).toEqual({});
  });
});
