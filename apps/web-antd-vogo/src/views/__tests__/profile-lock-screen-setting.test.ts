import { createApp, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ProfileLockScreenSetting from '../_core/profile/lock-screen-setting.vue';

const api = vi.hoisted(() => ({
  getLockScreenPreferencesApi: vi.fn(),
  saveLockScreenPreferencesApi: vi.fn(async () => undefined),
}));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/core/lock-screen', () => api);
vi.mock('#/components/lock-screen-image-picker.vue', () => ({ default: { render: () => null } }));

const tenant = {
  color: '',
  imageId: '0',
  intervalSeconds: 30,
  mode: 'gallery' as const,
  playMode: 'sequential' as const,
};

let unmount: (() => void) | undefined;

afterEach(() => {
  unmount?.();
  unmount = undefined;
  document.body.replaceChildren();
  vi.clearAllMocks();
});

async function settle() {
  for (let i = 0; i < 10; i += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountSetting() {
  api.getLockScreenPreferencesApi.mockResolvedValue({
    allowUserOverride: true,
    tenant,
    user: null,
  });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(ProfileLockScreenSetting);
  app.use(Antd);
  app.mount(host);
  unmount = () => app.unmount();
  await settle();
  return host;
}

function clickRadio(host: HTMLElement, text: string) {
  const label = [...host.querySelectorAll('label')].find((item) =>
    item.textContent?.includes(text),
  );
  label!.querySelector('input')!.click();
}

describe('profile lock screen setting', () => {
  it('saves my own color and can go back to the administrator setting', async () => {
    const host = await mountSetting();

    clickRadio(host, 'core.profile.lockScreenCustom');
    await settle();
    clickRadio(host, 'system.texts.lockScreenModeColor');
    await settle();
    const color = host.querySelector<HTMLInputElement>('input[type="color"]')!;
    color.value = '#0f766e';
    color.dispatchEvent(new Event('input', { bubbles: true }));
    host.querySelector<HTMLButtonElement>('button.ant-btn-primary')!.click();
    await settle();

    expect(api.saveLockScreenPreferencesApi).toHaveBeenCalledWith(
      expect.objectContaining({ color: '#0f766e', mode: 'color' }),
    );

    clickRadio(host, 'core.profile.lockScreenFollowTenant');
    await settle();
    host.querySelector<HTMLButtonElement>('button.ant-btn-primary')!.click();
    await settle();

    expect(api.saveLockScreenPreferencesApi).toHaveBeenLastCalledWith(null);
  });

  it('only explains the rule when the administrator does not allow personal settings', async () => {
    api.getLockScreenPreferencesApi.mockResolvedValueOnce({
      allowUserOverride: false,
      tenant,
      user: null,
    });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp(ProfileLockScreenSetting);
    app.use(Antd);
    app.mount(host);
    unmount = () => app.unmount();
    await settle();

    expect(host.textContent).toContain('core.profile.lockScreenManagedByAdmin');
    expect(host.querySelector('button.ant-btn-primary')).toBeNull();
  });
});
