import type { ShortcutKeyAction, ShortcutKeyBindings } from '@vben/preferences';

/**
 * 全局快捷键按键组合的解析、校验和显示。组合的写法见 `ShortcutKeyBindings`：
 * 修饰键按 `Mod`、`Ctrl`、`Alt`、`Shift` 的顺序在前，最后是 `KeyboardEvent.code`。
 * 用 code 而不用 key：macOS 上按住 ⌥ 时 key 会变成特殊字符（⌥L 是 `¬`）。
 */

type ShortcutModifier = 'Alt' | 'Ctrl' | 'Mod' | 'Shift';

type ShortcutKeyProblem =
  | 'conflict'
  | 'needsModifier'
  | 'reserved'
  | 'unsupported';

interface ShortcutKeyProblemDetail {
  conflictWith?: ShortcutKeyAction;
  problem: ShortcutKeyProblem;
}

interface ShortcutKeyEventLike {
  altKey: boolean;
  code: string;
  ctrlKey: boolean;
  key?: string;
  metaKey: boolean;
  shiftKey: boolean;
}

/** 依次匹配的全局快捷键；两个快捷键的组合相同时（只可能来自手改的数据），排在前面的生效。 */
const SHORTCUT_KEY_ACTIONS: readonly ShortcutKeyAction[] = [
  'globalSearch',
  'globalPreferences',
  'globalLockScreen',
  'globalLogout',
];

const MODIFIER_ORDER: readonly ShortcutModifier[] = [
  'Mod',
  'Ctrl',
  'Alt',
  'Shift',
];

/** 至少包含其中一个，单独按字母或只加 Shift 会和正常输入冲突。 */
const PRIMARY_MODIFIERS = new Set<ShortcutModifier>(['Alt', 'Ctrl', 'Mod']);

const MODIFIER_CODES = new Set([
  'AltLeft',
  'AltRight',
  'ControlLeft',
  'ControlRight',
  'MetaLeft',
  'MetaRight',
  'OSLeft',
  'OSRight',
  'ShiftLeft',
  'ShiftRight',
]);

/** 可以绑定的标点键及其显示字符 */
const PUNCTUATION_LABELS: Readonly<Record<string, string>> = {
  Backquote: '`',
  Backslash: '\\',
  BracketLeft: '[',
  BracketRight: ']',
  Comma: ',',
  Equal: '=',
  Minus: '-',
  Period: '.',
  Quote: "'",
  Semicolon: ';',
  Slash: '/',
};

const LETTER_CODE = /^Key[A-Z]$/;
const DIGIT_CODE = /^Digit\d$/;
const FUNCTION_CODE = /^F(?:[1-9]|1[0-2])$/;

/**
 * 不允许绑定的组合：浏览器或系统自己处理、页面拦不住的（关闭、新建标签页和窗口、切换标签页、退出），
 * 以及拦下后会让常用操作失效的（全选、复制、粘贴、撤销、查找、打印、保存、刷新、缩放、地址栏）。
 */
const RESERVED_MOD_LETTERS = [
  'A',
  'C',
  'F',
  'H',
  'L',
  'M',
  'N',
  'P',
  'Q',
  'R',
  'S',
  'T',
  'V',
  'W',
  'X',
  'Y',
  'Z',
];
const RESERVED_MOD_DIGITS = ['0', '1', '2', '3', '4', '5', '6', '7', '8', '9'];
const RESERVED_COMBOS = new Set([
  'Alt+F4',
  'Mod+Equal',
  'Mod+Minus',
  'Mod+Shift+KeyI',
  'Mod+Shift+KeyN',
  'Mod+Shift+KeyR',
  'Mod+Shift+KeyT',
  'Mod+Shift+KeyW',
  'Mod+Shift+KeyZ',
  ...RESERVED_MOD_LETTERS.map((letter) => `Mod+Key${letter}`),
  ...RESERVED_MOD_DIGITS.map((digit) => `Mod+Digit${digit}`),
]);

const MODIFIER_KEYS = new Set(['Alt', 'Control', 'Meta', 'OS', 'Shift']);

/** 只按下了修饰键（还在等主键）。 */
function isModifierPress(
  event: Pick<ShortcutKeyEventLike, 'code' | 'key'>,
): boolean {
  return MODIFIER_CODES.has(event.code) || MODIFIER_KEYS.has(event.key ?? '');
}

/** 屏幕键盘、远程控制工具发出的按键可能没有 code，这时按 key 推出对应的 code。 */
function codeFromKey(key: string | undefined): string {
  if (!key) return '';
  if (/^[a-z]$/i.test(key)) return `Key${key.toUpperCase()}`;
  if (/^\d$/.test(key)) return `Digit${key}`;
  if (FUNCTION_CODE.test(key)) return key;
  const punctuation = Object.entries(PUNCTUATION_LABELS).find(
    ([, label]) => label === key,
  );
  return punctuation?.[0] ?? '';
}

function isSupportedKeyCode(code: string): boolean {
  return (
    LETTER_CODE.test(code) ||
    DIGIT_CODE.test(code) ||
    FUNCTION_CODE.test(code) ||
    Object.hasOwn(PUNCTUATION_LABELS, code)
  );
}

function isModifier(token: string): token is ShortcutModifier {
  return (MODIFIER_ORDER as readonly string[]).includes(token);
}

function joinCombo(
  modifiers: ReadonlySet<ShortcutModifier>,
  code: string,
): string {
  return [
    ...MODIFIER_ORDER.filter((modifier) => modifiers.has(modifier)),
    code,
  ].join('+');
}

/**
 * 把保存的组合整理成本系统上的标准写法；写法不对时返回 null。
 * macOS 以外没有单独的 ⌃，macOS 上保存的 `Ctrl` 按 `Mod` 处理。
 */
function normalizeCombo(text: unknown, isMac: boolean): null | string {
  if (typeof text !== 'string') return null;
  const tokens = text.split('+');
  const code = tokens.pop() ?? '';
  if (!isSupportedKeyCode(code)) return null;
  const modifiers = new Set<ShortcutModifier>();
  for (const token of tokens) {
    if (!isModifier(token)) return null;
    modifiers.add(!isMac && token === 'Ctrl' ? 'Mod' : token);
  }
  return joinCombo(modifiers, code);
}

/** 按下的组合；只按了修饰键、按键不能绑定或用了 macOS 以外的 Windows 键时返回 null。 */
function comboFromEvent(
  event: ShortcutKeyEventLike,
  isMac: boolean,
): null | string {
  const { altKey, ctrlKey, metaKey, shiftKey } = event;
  const code = event.code || codeFromKey(event.key);
  if (!isSupportedKeyCode(code) || (!isMac && metaKey)) return null;
  const modifiers = new Set<ShortcutModifier>();
  if (isMac ? metaKey : ctrlKey) modifiers.add('Mod');
  if (isMac && ctrlKey) modifiers.add('Ctrl');
  if (altKey) modifiers.add('Alt');
  if (shiftKey) modifiers.add('Shift');
  return joinCombo(modifiers, code);
}

function keyLabel(code: string): string {
  if (LETTER_CODE.test(code)) return code.slice('Key'.length);
  if (DIGIT_CODE.test(code)) return code.slice('Digit'.length);
  return PUNCTUATION_LABELS[code] ?? code;
}

function modifierLabel(modifier: ShortcutModifier, isMac: boolean): string {
  const labels: Record<ShortcutModifier, string> = isMac
    ? { Alt: '⌥', Ctrl: '⌃', Mod: '⌘', Shift: '⇧' }
    : { Alt: 'Alt', Ctrl: 'Ctrl', Mod: 'Ctrl', Shift: 'Shift' };
  return labels[modifier];
}

/** 组合里每个键的显示文字，如 macOS 上的 `['⌘', 'K']`、其他系统上的 `['Ctrl', 'K']`。 */
function formatCombo(combo: string, isMac: boolean): string[] {
  const normalized = normalizeCombo(combo, isMac);
  if (!normalized) return [];
  const tokens = normalized.split('+');
  const code = tokens.pop() ?? '';
  return [
    ...tokens
      .filter((token) => isModifier(token))
      .map((token) => modifierLabel(token, isMac)),
    keyLabel(code),
  ];
}

/** 组合本身能不能用：要有 Ctrl、Alt 或 ⌘，不能是浏览器或常用操作占用的组合。 */
function findRuleProblem(combo: string): null | ShortcutKeyProblem {
  const tokens = combo.split('+');
  if (
    !tokens.some((token) => isModifier(token) && PRIMARY_MODIFIERS.has(token))
  ) {
    return 'needsModifier';
  }
  return RESERVED_COMBOS.has(combo) ? 'reserved' : null;
}

/** 给 `action` 设置 `combo` 时的问题；没有问题时返回 null。`bindings` 是当前各快捷键的组合。 */
function findComboProblem(
  combo: string,
  action: ShortcutKeyAction,
  bindings: ShortcutKeyBindings,
  isMac: boolean,
): null | ShortcutKeyProblemDetail {
  const normalized = normalizeCombo(combo, isMac);
  if (!normalized) return { problem: 'unsupported' };
  const problem = findRuleProblem(normalized);
  if (problem) return { problem };
  const conflictWith = SHORTCUT_KEY_ACTIONS.find(
    (other) =>
      other !== action && normalizeCombo(bindings[other], isMac) === normalized,
  );
  return conflictWith ? { conflictWith, problem: 'conflict' } : null;
}

/** 当前生效的组合：保存的组合缺失、写法不对或不允许绑定时用默认组合。 */
function resolveBindings(
  saved: Partial<Record<ShortcutKeyAction, unknown>> | undefined,
  defaults: ShortcutKeyBindings,
  isMac: boolean,
): ShortcutKeyBindings {
  const resolve = (action: ShortcutKeyAction): string => {
    const combo = normalizeCombo(saved?.[action], isMac);
    return combo && !findRuleProblem(combo) ? combo : defaults[action];
  };
  return {
    globalLockScreen: resolve('globalLockScreen'),
    globalLogout: resolve('globalLogout'),
    globalPreferences: resolve('globalPreferences'),
    globalSearch: resolve('globalSearch'),
  };
}

export type {
  ShortcutKeyEventLike,
  ShortcutKeyProblem,
  ShortcutKeyProblemDetail,
};

export {
  comboFromEvent,
  findComboProblem,
  formatCombo,
  isModifierPress,
  normalizeCombo,
  resolveBindings,
  SHORTCUT_KEY_ACTIONS,
};
