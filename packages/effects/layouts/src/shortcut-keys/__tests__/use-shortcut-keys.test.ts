import { effectScope, ref } from 'vue';

import {
  initPreferences,
  preferences,
  preferencesManager,
  updatePreferences,
} from '@vben/preferences';

import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';

import { useShortcutKey, useShortcutKeyLabel } from '../use-shortcut-keys';

const accessStore = vi.hoisted(() => ({ isLockScreen: false }));

vi.mock('@vben/stores', () => ({ useAccessStore: () => accessStore }));

vi.mock('@vben/utils', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vben/utils')>()),
  isMacOs: () => false,
}));

const scopes: Array<ReturnType<typeof effectScope>> = [];

/** 像组件 setup 一样注册快捷键，测试结束时卸载。 */
function register(...args: Parameters<typeof useShortcutKey>) {
  const scope = effectScope();
  scope.run(() => useShortcutKey(...args));
  scopes.push(scope);
  return scope;
}

function press(
  code: string,
  modifiers: Partial<
    Record<'altKey' | 'ctrlKey' | 'metaKey' | 'shiftKey', boolean>
  > = {},
  init: KeyboardEventInit = {},
) {
  const event = new KeyboardEvent('keydown', {
    bubbles: true,
    cancelable: true,
    code,
    ...modifiers,
    ...init,
  });
  window.dispatchEvent(event);
  return event;
}

beforeAll(async () => {
  await initPreferences({ namespace: 'shortcut-keys-test' });
});

afterEach(() => {
  accessStore.isLockScreen = false;
  while (scopes.length > 0) scopes.pop()?.stop();
  updatePreferences({
    shortcutKeys: structuredClone(
      preferencesManager.getInitialPreferences().shortcutKeys,
    ),
  });
});

describe('useShortcutKey', () => {
  it('runs the handler for the default combo and keeps the browser from acting on it', () => {
    const openSearch = vi.fn();
    register('globalSearch', openSearch);

    const event = press('KeyK', { ctrlKey: true });

    expect(openSearch).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(true);
  });

  it('follows a combo changed in the preferences', () => {
    const openSearch = vi.fn();
    register('globalSearch', openSearch);
    updatePreferences({
      shortcutKeys: { bindings: { globalSearch: 'Alt+Shift+KeyF' } },
    });

    const oldCombo = press('KeyK', { ctrlKey: true });
    press('KeyF', { altKey: true, shiftKey: true });

    expect(oldCombo.defaultPrevented).toBe(false);
    expect(openSearch).toHaveBeenCalledTimes(1);
  });

  it('lets an Alt key that types a character into a text field type instead of locking the screen', () => {
    const lock = vi.fn();
    register('globalLockScreen', lock);
    const input = document.createElement('input');
    document.body.append(input);

    // German Mac layout: Option+L types "@".
    const typing = new KeyboardEvent('keydown', {
      altKey: true,
      bubbles: true,
      cancelable: true,
      code: 'KeyL',
      key: '@',
    });
    input.dispatchEvent(typing);
    // Outside a text field the same combo still locks the screen.
    press('KeyL', { altKey: true }, { key: '@' });

    expect(typing.defaultPrevented).toBe(false);
    expect(lock).toHaveBeenCalledTimes(1);
    input.remove();
  });

  it('does nothing while the shortcut or all shortcuts are turned off', () => {
    const lock = vi.fn();
    register('globalLockScreen', lock);

    updatePreferences({ shortcutKeys: { globalLockScreen: false } });
    press('KeyL', { altKey: true });
    updatePreferences({
      shortcutKeys: { enable: false, globalLockScreen: true },
    });
    press('KeyL', { altKey: true });

    expect(lock).not.toHaveBeenCalled();
  });

  it('runs only the newest registration that is active', () => {
    const headerLogout = vi.fn();
    const dropdownLogout = vi.fn();
    const dropdownShown = ref(false);
    register('globalLogout', headerLogout);
    register('globalLogout', dropdownLogout, dropdownShown);

    press('KeyQ', { altKey: true });
    dropdownShown.value = true;
    press('KeyQ', { altKey: true });

    expect(headerLogout).toHaveBeenCalledTimes(1);
    expect(dropdownLogout).toHaveBeenCalledTimes(1);
  });

  it('ignores shortcuts while the screen is locked', () => {
    const openSearch = vi.fn();
    register('globalSearch', openSearch);
    accessStore.isLockScreen = true;

    const event = press('KeyK', { ctrlKey: true });

    expect(openSearch).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(false);
  });

  it('ignores held keys and keys pressed while composing text', () => {
    const openSearch = vi.fn();
    register('globalSearch', openSearch);

    press('KeyK', { ctrlKey: true }, { repeat: true });
    press('KeyK', { ctrlKey: true }, { isComposing: true });

    expect(openSearch).not.toHaveBeenCalled();
  });

  it('stops once the component is unmounted', () => {
    const openSearch = vi.fn();
    register('globalSearch', openSearch).stop();

    press('KeyK', { ctrlKey: true });

    expect(openSearch).not.toHaveBeenCalled();
  });
});

describe('useShortcutKeyLabel', () => {
  it('shows the current combo and hides it while the shortcut is off', () => {
    const scope = effectScope();
    scopes.push(scope);
    const label = scope.run(() => useShortcutKeyLabel('globalLockScreen'));

    expect(label?.value).toEqual(['Alt', 'L']);
    updatePreferences({
      shortcutKeys: { bindings: { globalLockScreen: 'Mod+Shift+KeyL' } },
    });
    expect(label?.value).toEqual(['Ctrl', 'Shift', 'L']);
    updatePreferences({ shortcutKeys: { globalLockScreen: false } });
    expect(label?.value).toBeNull();
    expect(preferences.shortcutKeys.enable).toBe(true);
  });
});
