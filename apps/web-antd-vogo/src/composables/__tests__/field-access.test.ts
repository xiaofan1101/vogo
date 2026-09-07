import type { FieldAccess } from '#/api/core/field-access';

import { createApp, defineComponent, h, nextTick, resolveComponent } from 'vue';

import { Form, Input } from 'ant-design-vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { registerFieldAwareControls } from '#/components/field-aware-controls';

const mocks = vi.hoisted(() => ({ store: { accessToken: 'fixture' }, load: vi.fn() }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => mocks.store }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: mocks.load }));
import { fieldAwarePayload, refreshFieldAccess, useFieldAccess } from '../use-field-access';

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
  },
  routes: {
    'POST /admin/user/edit': {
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
  mocks.store.accessToken += 'x';
  mocks.load.mockReset().mockResolvedValue(contract);
});

describe('effective field permissions', () => {
  it('renders hidden, readonly, and editable form controls with the actual Ant Design components', async () => {
    await refreshFieldAccess();
    const element = document.createElement('div');
    document.body.append(element);
    const app = createApp(
      defineComponent({
        setup() {
          useFieldAccess('system:user');
          const Item = resolveComponent('AFormItem');
          return () =>
            h(
              Form,
              { model: { phone: 'private', realName: 'shown', gender: 0 } },
              {
                default: () =>
                  ['phone', 'realName', 'gender'].map((name) =>
                    h(Item, { name }, { default: () => h(Input, { 'data-testid': name }) }),
                  ),
              },
            );
        },
      }),
    );
    registerFieldAwareControls(app);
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
    } finally {
      app.unmount();
      element.remove();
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
    expect(fieldAwarePayload('post', '/admin/user/edit', draft)).toEqual({
      id: draft.id,
      gender: 0,
      profile: { city: 'A' },
      contacts: [{ name: 'Contact' }],
    });
    expect(draft.phone).toBe('private');
    expect(draft.profile.note).toBe('readonly');
    expect(draft.contacts[0]?.phone).toBe('hidden');
    expect(fieldAwarePayload('post', '/admin/member/edit', draft)).toBe(draft);
  });

  it('uses resource-specific visibility and distinguishes readonly from hidden controls', async () => {
    await refreshFieldAccess();
    let access: ReturnType<typeof useFieldAccess>;
    const element = document.createElement('div');
    const app = createApp(
      defineComponent({
        setup() {
          access = useFieldAccess('system:user');
          return () => h('div');
        },
      }),
    );
    app.mount(element);
    await nextTick();
    expect(access!.canView('phone')).toBe(false);
    expect(access!.canView('realName')).toBe(true);
    expect(access!.canEdit('realName')).toBe(false);
    expect(access!.canView('phone', 'member:tenant-member')).toBe(true);
    expect(access!.canEdit(['profile', 'note'])).toBe(false);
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
    mocks.store.accessToken += 'new-account';
    await refreshFieldAccess();
    finishOld({ modes: {}, routes: {} });
    await old;
    expect(fieldAwarePayload('post', '/admin/user/edit', { phone: 'private' })).toEqual({});
  });
});
