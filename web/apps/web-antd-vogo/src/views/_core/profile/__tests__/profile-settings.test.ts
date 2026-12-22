import type { Component, PropType } from 'vue';

import type { UserApi } from '#/api/system/user';

import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { StepUpInterrupted } from '#/utils/response-error-code';

import ProfileBase from '../base-setting.vue';
import ProfileNotificationSetting from '../notification-setting.vue';

interface SettingItem {
  fieldName: string;
  label: string;
  value: boolean;
}

const api = vi.hoisted(() => ({
  getPreferences: vi.fn(),
  setUserInfo: vi.fn(),
  updatePreferences: vi.fn(),
  updateProfile: vi.fn(),
  userInfo: vi.fn(),
}));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api', () => ({ getUserInfoApi: api.userInfo }));
vi.mock('#/api/system/user', () => ({
  getNotificationPreferencesApi: api.getPreferences,
  updateCurrentUserProfileApi: api.updateProfile,
  updateNotificationPreferencesApi: api.updatePreferences,
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ setUserInfo: api.setUserInfo }) }));
vi.mock('@vben/common-ui', () => ({
  // 每个通知类型一个开关：显示当前值，点击时按开关切换后的值发出 change。
  ProfileNotificationSetting: defineComponent({
    props: { formSchema: { default: () => [], type: Array as PropType<SettingItem[]> } },
    emits: ['change'],
    setup(props, { emit }) {
      return () =>
        h(
          'div',
          props.formSchema.map((item) =>
            h(
              'button',
              {
                'aria-checked': String(item.value),
                'data-field': item.fieldName,
                onClick: () => emit('change', { fieldName: item.fieldName, value: !item.value }),
                role: 'switch',
                type: 'button',
              },
              item.label,
            ),
          ),
        );
    },
  }),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

const reported = vi.fn();

async function mount(component: Component, props: Record<string, unknown> = {}) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(component, props);
  app.use(Antd);
  // 通知开关保存失败时把错误交给请求层提示，这里收下，避免成为未处理的拒绝。
  app.config.errorHandler = reported;
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

async function typeInto(input: HTMLInputElement, value: string) {
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

function switchOf(host: HTMLElement, fieldName: string) {
  return host.querySelector<HTMLButtonElement>(`[data-field="${fieldName}"]`)!;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('profile settings', () => {
  it('saves the edited profile to the server and refreshes the signed-in user', async () => {
    const profile = {
      deptName: '',
      email: 'alice@example.com',
      gender: 0,
      phone: '',
      postNames: [],
      realName: 'Alice',
      roleNames: [],
      userId: '1',
      username: 'alice',
    } satisfies UserApi.Profile;
    api.updateProfile.mockResolvedValue({});
    api.userInfo.mockResolvedValue({ realName: 'Alice Chen', username: 'alice' });
    const saved = vi.fn();
    const host = await mount(ProfileBase, { onSaved: saved, profile });
    const inputs = [...host.querySelectorAll<HTMLInputElement>('input.ant-input')];
    expect(inputs.map((input) => input.value)).toEqual(['Alice', 'alice@example.com', '']);

    await typeInto(inputs[0]!, ' Alice Chen ');
    await typeInto(inputs[2]!, ' 13800000000 ');
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(api.updateProfile).toHaveBeenCalledWith({
      email: 'alice@example.com',
      gender: 0,
      phone: '13800000000',
      realName: 'Alice Chen',
    });
    expect(api.setUserInfo).toHaveBeenCalledWith({ realName: 'Alice Chen', username: 'alice' });
    expect(saved).toHaveBeenCalled();
  });

  it('shows the saved notification preferences and saves every change', async () => {
    api.getPreferences.mockResolvedValue({
      accountSecurity: true,
      systemMessage: false,
      todoTask: true,
    });
    api.updatePreferences.mockResolvedValue({});
    const host = await mount(ProfileNotificationSetting);

    expect(switchOf(host, 'systemMessage').getAttribute('aria-checked')).toBe('false');

    switchOf(host, 'systemMessage').click();
    await flush();

    expect(api.updatePreferences).toHaveBeenCalledWith({
      accountSecurity: true,
      systemMessage: true,
      todoTask: true,
    });
    expect(switchOf(host, 'systemMessage').getAttribute('aria-checked')).toBe('true');
  });

  it('puts a notification switch back when saving it fails', async () => {
    api.getPreferences.mockResolvedValue({
      accountSecurity: true,
      systemMessage: true,
      todoTask: true,
    });
    api.updatePreferences.mockRejectedValue(new Error('network'));
    const host = await mount(ProfileNotificationSetting);

    switchOf(host, 'todoTask').click();
    await flush();

    expect(api.updatePreferences).toHaveBeenCalledWith(
      expect.objectContaining({ todoTask: false }),
    );
    expect(switchOf(host, 'todoTask').getAttribute('aria-checked')).toBe('true');
  });

  it('keeps security alerts on when the authenticator code is not entered', async () => {
    api.getPreferences.mockResolvedValue({
      accountSecurity: true,
      systemMessage: true,
      todoTask: true,
    });
    api.updatePreferences.mockRejectedValue(new StepUpInterrupted(undefined));
    const host = await mount(ProfileNotificationSetting);

    switchOf(host, 'accountSecurity').click();
    await flush();

    expect(switchOf(host, 'accountSecurity').getAttribute('aria-checked')).toBe('true');
    // 取消输入动态码是正常操作，不当成页面错误。
    expect(reported).not.toHaveBeenCalled();
  });
});
