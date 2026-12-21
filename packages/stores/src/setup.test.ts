import { createApp, nextTick, ref } from 'vue';

import { defineStore } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useAccessStore } from './modules/access';
import { initStores, resetAllStores } from './setup';

function testApp() {
  return createApp({});
}

describe('resetAllStores', () => {
  beforeEach(async () => {
    localStorage.clear();
    await initStores(testApp(), { namespace: 'test' });
  });

  it('resets options stores and setup stores with custom $reset while skipping setup stores without $reset', () => {
    const useSetupWithoutResetStore = defineStore(
      'test-setup-without-reset',
      () => {
        const value = ref('initial');
        return { value };
      },
    );

    const useOptionsStore = defineStore('test-options', {
      state: () => ({
        count: 0,
      }),
    });

    const customResetSpy = vi.fn();
    const useSetupWithResetStore = defineStore('test-setup-with-reset', () => {
      const label = ref('initial');
      function $reset() {
        customResetSpy();
        label.value = 'initial';
      }
      return { $reset, label };
    });

    // Register the setup store without $reset first so iteration hits it before the others.
    const setupWithoutResetStore = useSetupWithoutResetStore();
    const optionsStore = useOptionsStore();
    const setupWithResetStore = useSetupWithResetStore();

    setupWithoutResetStore.value = 'changed';
    optionsStore.count = 42;
    setupWithResetStore.label = 'changed';

    expect(() => resetAllStores()).not.toThrow();

    expect(setupWithoutResetStore.value).toBe('changed');
    expect(optionsStore.count).toBe(0);
    expect(setupWithResetStore.label).toBe('initial');
    expect(customResetSpy).toHaveBeenCalledTimes(1);
  });

  it('rethrows real errors thrown by custom $reset implementations', () => {
    const useFailingResetStore = defineStore('test-failing-reset', () => {
      function $reset() {
        throw new Error('custom reset failed');
      }
      return { $reset };
    });

    useFailingResetStore();

    expect(() => resetAllStores()).toThrow('custom reset failed');
  });
});

it('persists only screen lock state for cookie-authenticated applications', async () => {
  localStorage.clear();
  const pinia = await initStores(testApp(), {
    browserSession: true,
    namespace: 'cookies',
  });
  const access = useAccessStore(pinia);
  access.setAccessToken('sensitive');
  access.browserSession = 'proof';
  access.setAccessCodes(['permission']);
  access.lockScreen();
  await nextTick();
  expect(JSON.parse(localStorage.getItem('cookies-core-access')!)).toEqual({
    isLockScreen: true,
    lockedAt: expect.any(Number),
  });
  const other = await initStores(testApp(), { namespace: 'other' });
  useAccessStore(other).setAccessToken('sample');
  await nextTick();
  expect(
    JSON.parse(localStorage.getItem('other-core-access')!).accessToken,
  ).toBe('sample');
});
