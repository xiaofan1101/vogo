import type { App } from 'vue';

import { createApp, h, nextTick, ref } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

const accessStore = vi.hoisted(() => ({
  isLockScreen: false,
  lockScreen() {
    this.isLockScreen = true;
  },
  unlockScreen() {
    this.isLockScreen = false;
  },
}));

vi.mock('@vben/locales', () => ({
  $t: (key: string) => key,
  useI18n: () => ({ locale: ref('zh-CN') }),
}));
vi.mock('@vben/stores', () => ({
  storeToRefs: () => ({ lockScreenPassword: ref() }),
  useAccessStore: () => accessStore,
}));

import LockScreen from '../lock-screen.vue';

let activeApp: App | undefined;

afterEach(() => {
  activeApp?.unmount();
  activeApp = undefined;
  document.body.replaceChildren();
});

async function settle() {
  for (let i = 0; i < 10; i += 1) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function submitPassword(unlock: (password: string) => Promise<void>, password: string) {
  accessStore.lockScreen();
  const host = document.createElement('div');
  document.body.append(host);
  activeApp = createApp({ render: () => h(LockScreen, { unlock }) });
  activeApp.mount(host);
  await settle();
  host.querySelector<HTMLElement>('.cursor-pointer')!.click();
  await settle();
  const input = host.querySelector<HTMLInputElement>('input[name="password"]')!;
  input.value = password;
  input.dispatchEvent(new Event('input'));
  await settle();
  input.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'Enter' }));
  await settle();
  return accessStore;
}

describe('lock screen', () => {
  it('unlocks only after the server accepts the login password', async () => {
    const unlock = vi.fn(async () => {});

    const accessStore = await submitPassword(unlock, 'Login-Pass-1!');

    expect(unlock).toHaveBeenCalledWith('Login-Pass-1!');
    expect(accessStore.isLockScreen).toBe(false);
  });

  it('stays locked when the server rejects the password', async () => {
    const unlock = vi.fn(async () => {
      throw new Error('登录密码不正确');
    });

    const accessStore = await submitPassword(unlock, 'wrong');

    expect(unlock).toHaveBeenCalledWith('wrong');
    expect(accessStore.isLockScreen).toBe(true);
  });
});
