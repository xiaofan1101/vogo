import { createApp, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import ProfileLockScreenSetting from '../lock-screen-setting.vue';

const api = vi.hoisted(() => ({
  getLockScreenPreferencesApi: vi.fn(),
  updateLockScreenPreferencesApi: vi.fn(async () => undefined),
}));

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}${JSON.stringify(params)}` : key,
}));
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

async function mountSetting(allowUserOverride = true, tenantMinutes = 0) {
  api.getLockScreenPreferencesApi.mockResolvedValue({
    allowUserOverride,
    autoLock: { minutes: tenantMinutes, tenantMinutes, userMinutes: null },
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

    expect(api.updateLockScreenPreferencesApi).toHaveBeenCalledWith({
      autoLockMinutes: null,
      settings: expect.objectContaining({ color: '#0f766e', mode: 'color' }),
    });

    clickRadio(host, 'core.profile.lockScreenFollowTenant');
    await settle();
    host.querySelector<HTMLButtonElement>('button.ant-btn-primary')!.click();
    await settle();

    expect(api.updateLockScreenPreferencesApi).toHaveBeenLastCalledWith({
      autoLockMinutes: null,
      settings: null,
    });
  });

  it('still saves the auto-lock time when the administrator controls the background', async () => {
    const host = await mountSetting(false, 15);

    expect(host.textContent).toContain('core.profile.lockScreenManagedByAdmin');
    expect(host.textContent).toContain(
      String.raw`core.profile.autoLockLimit{"duration":"system.texts.lockScreenDurationMinutes{\"value\":15}"}`,
    );
    expect(host.querySelector('input[type="radio"]')).toBeNull();

    host
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await settle();
    const labels = [...document.querySelectorAll('.ant-select-item-option')].map(
      (item) => item.textContent,
    );
    const after = (minutes: number) =>
      `system.texts.lockScreenAutoLockAfter{"duration":"system.texts.lockScreenDurationMinutes{\\"value\\":${minutes}}"}`;
    expect(labels).toEqual([
      `core.profile.autoLockFollowTenant{"value":${JSON.stringify(after(15))}}`,
      after(5),
      after(10),
      after(15),
    ]);
    document.querySelectorAll<HTMLElement>('.ant-select-item-option')[1]!.click();
    await settle();
    host.querySelector<HTMLButtonElement>('button.ant-btn-primary')!.click();
    await settle();

    expect(api.updateLockScreenPreferencesApi).toHaveBeenCalledWith({
      autoLockMinutes: 5,
      settings: null,
    });
  });
});
