import type { App } from 'vue';

import { createApp, h, nextTick, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

const accessStore = vi.hoisted(() => ({
  isLockScreen: false,
  lockedAt: null as null | number,
  lockScreen() {
    this.isLockScreen = true;
    this.lockedAt = Date.now();
  },
  unlockScreen() {
    this.isLockScreen = false;
    this.lockedAt = null;
  },
}));

vi.mock('@vben/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}${JSON.stringify(params)}` : key,
  useI18n: () => ({ locale: ref('zh-CN') }),
}));
vi.mock('@vben/stores', () => ({
  useAccessStore: () => accessStore,
  useUserStore: () => ({
    userInfo: { realName: '张三', username: 'zhangsan' },
  }),
}));
vi.mock('@vben/preferences', () => ({
  preferences: {
    app: { name: 'Vogo' },
    logo: { enable: true, source: '/logo.svg' },
  },
}));

import type { LockScreenBackground } from '../types';

import LockScreen from '../lock-screen.vue';

let activeApp: App | undefined;

afterEach(() => {
  activeApp?.unmount();
  activeApp = undefined;
  document.body.replaceChildren();
  vi.useRealTimers();
});

async function settle() {
  for (let i = 0; i < 10; i += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountLockScreen(
  unlock: (password: string) => Promise<void>,
  background?: LockScreenBackground,
) {
  const host = document.createElement('div');
  document.body.append(host);
  activeApp = createApp({
    render: () => h(LockScreen, { background, unlock }),
  });
  activeApp.mount(host);
  await settle();
  return host;
}

async function submitPassword(
  unlock: (password: string) => Promise<void>,
  password: string,
) {
  accessStore.lockScreen();
  const host = await mountLockScreen(unlock);
  const input = host.querySelector<HTMLInputElement>('input[name="password"]')!;
  input.value = password;
  input.dispatchEvent(new Event('input'));
  await settle();
  host
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true }));
  await settle();
  return { host, input };
}

describe('lock screen', () => {
  it('greets the user by time of day and shows how long the screen has been locked', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-01T23:18:00'));
    accessStore.lockScreen();
    vi.setSystemTime(new Date('2026-12-01T23:30:20'));

    const host = await mountLockScreen(vi.fn(async () => {}));

    expect(host.textContent).toContain(
      'ui.widgets.lockScreen.greeting.evening{"name":"张三"}',
    );
    expect(host.textContent).toContain(
      'ui.widgets.lockScreen.lockedMinutes{"minutes":12}',
    );
    expect(
      host.querySelector('[role="dialog"][aria-modal="true"]'),
    ).not.toBeNull();
  });

  it('uses a custom color instead of the theme color', async () => {
    const host = await mountLockScreen(
      vi.fn(async () => {}),
      { color: '#0f766e', mode: 'color' },
    );

    const root = host.querySelector<HTMLElement>('[role="dialog"]')!;
    expect(root.style.getPropertyValue('--lock-tint')).toBe('#0f766e');
  });

  it('plays gallery images in order and keeps a fixed image still', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const images = [
      { id: '1', url: 'https://img.test/1.jpg' },
      { id: '2', url: 'https://img.test/2.jpg' },
    ];
    const currentSrc = (host: HTMLElement) =>
      host
        .querySelector<HTMLImageElement>('img[src^="https://img.test"]')
        ?.getAttribute('src');

    const host = await mountLockScreen(
      vi.fn(async () => {}),
      {
        images,
        intervalSeconds: 10,
        mode: 'gallery',
        playMode: 'sequential',
      },
    );
    expect(currentSrc(host)).toBe('https://img.test/1.jpg');
    vi.advanceTimersByTime(10_000);
    await settle();
    expect(
      host.querySelectorAll('img[src="https://img.test/2.jpg"]'),
    ).toHaveLength(1);

    activeApp?.unmount();
    const fixed = await mountLockScreen(
      vi.fn(async () => {}),
      {
        images,
        intervalSeconds: 10,
        mode: 'gallery',
        playMode: 'fixed',
      },
    );
    vi.advanceTimersByTime(60_000);
    await settle();
    expect(currentSrc(fixed)).toBe('https://img.test/1.jpg');
  });

  it('unlocks only after the server accepts the login password', async () => {
    const unlock = vi.fn(async () => {});

    await submitPassword(unlock, 'Login-Pass-1!');

    expect(unlock).toHaveBeenCalledWith('Login-Pass-1!');
    expect(accessStore.isLockScreen).toBe(false);
  });

  it('stays locked and clears the password when the server rejects it', async () => {
    const unlock = vi.fn(async () => {
      throw new Error('登录密码不正确');
    });

    const { host, input } = await submitPassword(unlock, 'wrong');

    expect(unlock).toHaveBeenCalledWith('wrong');
    expect(accessStore.isLockScreen).toBe(true);
    expect(input.value).toBe('');
    expect(host.querySelector('[role="alert"]')?.textContent).toContain(
      'authentication.passwordErrorTip',
    );
  });

  it('does not call the server for an empty password', async () => {
    const unlock = vi.fn(async () => {});

    const { host } = await submitPassword(unlock, '');

    expect(unlock).not.toHaveBeenCalled();
    expect(host.querySelector('[role="alert"]')?.textContent).toContain(
      'authentication.passwordTip',
    );
  });
});
