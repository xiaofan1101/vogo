import type { VueWrapper } from '@vue/test-utils';

import type { ShortcutKeyBindings } from '@vben/preferences';

import { mount } from '@vue/test-utils';

import { afterEach, describe, expect, it, vi } from 'vitest';

import ShortcutKeyItem from '../shortcut-key-item.vue';

vi.mock('@vben/utils', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vben/utils')>()),
  isMacOs: () => false,
}));

vi.mock('@vben/locales', () => ({
  $t: (key: string, params?: Record<string, string>) =>
    params ? `${key}(${Object.values(params).join(',')})` : key,
}));

const BINDINGS: ShortcutKeyBindings = {
  globalLockScreen: 'Alt+KeyL',
  globalLogout: 'Alt+KeyQ',
  globalPreferences: 'Alt+Comma',
  globalSearch: 'Mod+KeyK',
};

const ACTION_LABELS = {
  globalLockScreen: 'Lock screen',
  globalLogout: 'Log out',
  globalPreferences: 'Preferences',
  globalSearch: 'Search',
};

const wrappers: VueWrapper[] = [];

function mountItem(props: Record<string, unknown> = {}): VueWrapper {
  const wrapper = mount(ShortcutKeyItem, {
    attachTo: document.body,
    props: {
      action: 'globalSearch',
      actionLabels: ACTION_LABELS,
      binding: BINDINGS.globalSearch,
      bindings: BINDINGS,
      defaultBinding: 'Mod+KeyK',
      enabled: true,
      ...props,
    },
    slots: { default: 'Search' },
  });
  wrappers.push(wrapper);
  return wrapper;
}

function press(
  code: string,
  modifiers: Partial<Record<'altKey' | 'ctrlKey' | 'shiftKey', boolean>> = {},
) {
  const event = new KeyboardEvent('keydown', {
    bubbles: true,
    cancelable: true,
    code,
    ...modifiers,
  });
  window.dispatchEvent(event);
  return event;
}

function recordButton(wrapper: VueWrapper) {
  return wrapper.get('[data-testid="shortcut-key-record"]');
}

afterEach(() => {
  while (wrappers.length > 0) wrappers.pop()?.unmount();
});

describe('shortcut key item', () => {
  it('shows the current combo', () => {
    const wrapper = mountItem();

    expect(recordButton(wrapper).text()).toBe('CtrlK');
  });

  it('saves the combo pressed after clicking the combo', async () => {
    const wrapper = mountItem();

    await recordButton(wrapper).trigger('click');
    expect(recordButton(wrapper).text()).toBe(
      'preferences.shortcutKeys.recording',
    );
    const event = press('KeyS', { altKey: true });
    await wrapper.vm.$nextTick();

    expect(event.defaultPrevented).toBe(true);
    expect(wrapper.emitted('update:binding')).toEqual([['Alt+KeyS']]);
    expect(recordButton(wrapper).text()).not.toBe(
      'preferences.shortcutKeys.recording',
    );
  });

  it('keeps the keys away from the page shortcuts and the drawer while recording', async () => {
    const pageListener = vi.fn();
    window.addEventListener('keydown', pageListener);
    const wrapper = mountItem();

    await recordButton(wrapper).trigger('click');
    press('KeyS', { altKey: true });
    window.removeEventListener('keydown', pageListener);

    expect(pageListener).not.toHaveBeenCalled();
  });

  it('waits while only modifiers are held', async () => {
    const wrapper = mountItem();

    await recordButton(wrapper).trigger('click');
    press('AltLeft', { altKey: true });
    await wrapper.vm.$nextTick();

    expect(wrapper.emitted('update:binding')).toBeUndefined();
    expect(recordButton(wrapper).text()).toBe(
      'preferences.shortcutKeys.recording',
    );
  });

  it('explains why a combo cannot be used and keeps recording', async () => {
    const wrapper = mountItem();

    await recordButton(wrapper).trigger('click');
    press('KeyL', { altKey: true });
    await wrapper.vm.$nextTick();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      'preferences.shortcutKeys.conflict(Lock screen)',
    );
    press('KeyS');
    await wrapper.vm.$nextTick();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      'preferences.shortcutKeys.needsModifier',
    );
    press('KeyC', { ctrlKey: true });
    await wrapper.vm.$nextTick();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      'preferences.shortcutKeys.reserved',
    );
    press('Space', { altKey: true });
    await wrapper.vm.$nextTick();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      'preferences.shortcutKeys.unsupported',
    );

    expect(wrapper.emitted('update:binding')).toBeUndefined();
    expect(recordButton(wrapper).text()).toBe(
      'preferences.shortcutKeys.recording',
    );
  });

  it('cancels with Esc or by clicking elsewhere', async () => {
    const wrapper = mountItem();

    await recordButton(wrapper).trigger('click');
    press('Escape');
    await wrapper.vm.$nextTick();
    expect(recordButton(wrapper).text()).toBe('CtrlK');

    await recordButton(wrapper).trigger('click');
    await recordButton(wrapper).trigger('blur');
    press('KeyS', { altKey: true });
    await wrapper.vm.$nextTick();

    expect(recordButton(wrapper).text()).toBe('CtrlK');
    expect(wrapper.emitted('update:binding')).toBeUndefined();
  });

  it('restores the default combo of a changed shortcut', async () => {
    expect(
      mountItem().find('[data-testid="shortcut-key-reset"]').exists(),
    ).toBe(false);
    const wrapper = mountItem({ binding: 'Alt+KeyS' });

    await wrapper.get('[data-testid="shortcut-key-reset"]').trigger('click');

    expect(wrapper.emitted('update:binding')).toEqual([['Mod+KeyK']]);
  });

  it('does not restore a default combo another shortcut now uses', async () => {
    const wrapper = mountItem({
      binding: 'Alt+KeyS',
      bindings: {
        ...BINDINGS,
        globalLogout: 'Mod+KeyK',
        globalSearch: 'Alt+KeyS',
      },
    });

    await wrapper.get('[data-testid="shortcut-key-reset"]').trigger('click');

    expect(wrapper.emitted('update:binding')).toBeUndefined();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      'preferences.shortcutKeys.conflict(Log out)',
    );
  });

  it('cannot be recorded while shortcuts are turned off', async () => {
    const wrapper = mountItem({ disabled: true });

    await recordButton(wrapper).trigger('click');
    press('KeyS', { altKey: true });

    expect(wrapper.emitted('update:binding')).toBeUndefined();
  });
});
