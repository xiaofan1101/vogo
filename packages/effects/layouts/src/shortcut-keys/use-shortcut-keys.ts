import type { ComputedRef, MaybeRefOrGetter } from 'vue';

import type { ShortcutKeyAction, ShortcutKeyBindings } from '@vben/preferences';

import { computed, onScopeDispose, toValue } from 'vue';

import { preferences, preferencesManager } from '@vben/preferences';
import { useAccessStore } from '@vben/stores';
import { isMacOs } from '@vben/utils';

import {
  comboFromEvent,
  formatCombo,
  resolveBindings,
  SHORTCUT_KEY_ACTIONS,
} from './combo';

/**
 * 全局快捷键统一在这里分发：组件只登记「按下某个快捷键时做什么」，
 * 按键组合和开关都从偏好设置读，页面上只挂一个 keydown 监听。
 */

interface ShortcutKeyRegistration {
  action: ShortcutKeyAction;
  handler: () => void;
  isActive: () => boolean;
}

let registrations: readonly ShortcutKeyRegistration[] = [];

/** 当前生效的按键组合，保存的组合无效时用默认组合。 */
function currentBindings(): ShortcutKeyBindings {
  return resolveBindings(
    preferences.shortcutKeys.bindings,
    preferencesManager.getInitialPreferences().shortcutKeys.bindings,
    isMacOs(),
  );
}

function isActionEnabled(action: ShortcutKeyAction): boolean {
  return preferences.shortcutKeys.enable && preferences.shortcutKeys[action];
}

/** 同一个快捷键可能有几处登记（如顶栏和用户菜单），只交给最后登记且当前可用的那一处。 */
function findRegistration(
  action: ShortcutKeyAction,
): ShortcutKeyRegistration | undefined {
  for (let index = registrations.length - 1; index >= 0; index -= 1) {
    const registration = registrations[index];
    if (registration?.action === action && registration.isActive())
      return registration;
  }
  return undefined;
}

const EDITABLE_TAGS = new Set(['INPUT', 'SELECT', 'TEXTAREA']);

/**
 * 焦点在输入框里、只按了 ⌥（Alt，可以加 Shift）、打出来的是一个字符时，这是在打字，不当快捷键：
 * 德语等键盘布局在 Mac 上用 ⌥L 打「@」，按 event.code 算出来正好是锁屏的 Alt+KeyL。
 */
function isTypingCharacter(event: KeyboardEvent): boolean {
  if (!event.altKey || event.ctrlKey || event.metaKey || event.key.length !== 1)
    return false;
  const target = event.target;
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || EDITABLE_TAGS.has(target.tagName))
  );
}

function handleKeydown(event: KeyboardEvent): void {
  // 按住不放的重复事件和输入法组字时的按键不算快捷键；页面里别处已处理的按键也不再处理。
  if (event.repeat || event.isComposing || event.defaultPrevented) return;
  if (isTypingCharacter(event)) return;
  const combo = comboFromEvent(event, isMacOs());
  if (!combo) return;
  const bindings = currentBindings();
  const action = SHORTCUT_KEY_ACTIONS.find(
    (item) => bindings[item] === combo && isActionEnabled(item),
  );
  // 锁屏时界面后面的功能都不可操作。
  if (!action || useAccessStore().isLockScreen) return;
  const registration = findRegistration(action);
  if (!registration) return;
  event.preventDefault();
  registration.handler();
}

/**
 * 登记全局快捷键的处理函数，组件卸载时自动撤销。
 * `active` 为 false 时这一处不处理，例如按钮不在顶栏显示时顶栏不处理退出登录快捷键。
 */
function useShortcutKey(
  action: ShortcutKeyAction,
  handler: () => void,
  active: MaybeRefOrGetter<boolean> = true,
): void {
  const registration: ShortcutKeyRegistration = {
    action,
    handler,
    isActive: () => toValue(active),
  };
  if (registrations.length === 0) {
    window.addEventListener('keydown', handleKeydown);
  }
  registrations = [...registrations, registration];

  onScopeDispose(() => {
    registrations = registrations.filter((item) => item !== registration);
    if (registrations.length === 0) {
      window.removeEventListener('keydown', handleKeydown);
    }
  });
}

/** 快捷键当前组合的显示文字（如 `['Alt', 'L']`），快捷键关闭或 `active` 为 false 时为 null。 */
function useShortcutKeyLabel(
  action: ShortcutKeyAction,
  active: MaybeRefOrGetter<boolean> = true,
): ComputedRef<null | string[]> {
  return computed(() =>
    toValue(active) && isActionEnabled(action)
      ? formatCombo(currentBindings()[action], isMacOs())
      : null,
  );
}

export { useShortcutKey, useShortcutKeyLabel };
