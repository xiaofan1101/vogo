import type { ShortcutKeyBindings } from '@vben/preferences';

import { describe, expect, it } from 'vitest';

import {
  comboFromEvent,
  findComboProblem,
  formatCombo,
  isModifierPress,
  resolveBindings,
} from '../combo';

const DEFAULTS: ShortcutKeyBindings = {
  globalLockScreen: 'Alt+KeyL',
  globalLogout: 'Alt+KeyQ',
  globalPreferences: 'Alt+Comma',
  globalSearch: 'Mod+KeyK',
};

function keyEvent(
  code: string,
  modifiers: Partial<
    Record<'altKey' | 'ctrlKey' | 'metaKey' | 'shiftKey', boolean>
  > = {},
) {
  return {
    altKey: false,
    code,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    ...modifiers,
  };
}

describe('comboFromEvent', () => {
  it('maps ⌘ to Mod on macOS and keeps Ctrl separate', () => {
    expect(comboFromEvent(keyEvent('KeyK', { metaKey: true }), true)).toBe(
      'Mod+KeyK',
    );
    expect(comboFromEvent(keyEvent('KeyK', { ctrlKey: true }), true)).toBe(
      'Ctrl+KeyK',
    );
  });

  it('maps Ctrl to Mod on other systems', () => {
    expect(comboFromEvent(keyEvent('KeyK', { ctrlKey: true }), false)).toBe(
      'Mod+KeyK',
    );
  });

  it('writes modifiers in a fixed order', () => {
    expect(
      comboFromEvent(
        keyEvent('Digit1', { altKey: true, ctrlKey: true, shiftKey: true }),
        false,
      ),
    ).toBe('Mod+Alt+Shift+Digit1');
  });

  it('ignores keys that cannot be bound', () => {
    expect(comboFromEvent(keyEvent('AltLeft', { altKey: true }), false)).toBe(
      null,
    );
    expect(comboFromEvent(keyEvent('Space', { altKey: true }), false)).toBe(
      null,
    );
    expect(comboFromEvent(keyEvent('Numpad1', { altKey: true }), false)).toBe(
      null,
    );
  });

  it('ignores the Windows key outside macOS', () => {
    expect(comboFromEvent(keyEvent('KeyK', { metaKey: true }), false)).toBe(
      null,
    );
  });

  it('reads the key when an on-screen keyboard leaves the code empty', () => {
    const withoutCode = (key: string) => ({
      ...keyEvent('', { altKey: true }),
      key,
    });

    expect(comboFromEvent(withoutCode(','), false)).toBe('Alt+Comma');
    expect(comboFromEvent(withoutCode('k'), false)).toBe('Alt+KeyK');
    expect(comboFromEvent(withoutCode('K'), false)).toBe('Alt+KeyK');
    expect(comboFromEvent(withoutCode('7'), false)).toBe('Alt+Digit7');
    expect(comboFromEvent(withoutCode('F2'), false)).toBe('Alt+F2');
    expect(comboFromEvent(withoutCode('Enter'), false)).toBeNull();
    expect(comboFromEvent(withoutCode(''), false)).toBeNull();
  });
});

describe('isModifierPress', () => {
  it('recognises modifier keys on both sides', () => {
    for (const code of ['AltRight', 'ControlLeft', 'MetaRight', 'ShiftLeft']) {
      expect(isModifierPress({ code })).toBe(true);
    }
    expect(isModifierPress({ code: '', key: 'Alt' })).toBe(true);
    expect(isModifierPress({ code: 'KeyA', key: 'a' })).toBe(false);
  });
});

describe('formatCombo', () => {
  it('shows symbols on macOS', () => {
    expect(formatCombo('Mod+Ctrl+Alt+Shift+KeyK', true)).toEqual([
      '⌘',
      '⌃',
      '⌥',
      '⇧',
      'K',
    ]);
  });

  it('shows key names elsewhere', () => {
    expect(formatCombo('Mod+Shift+Comma', false)).toEqual([
      'Ctrl',
      'Shift',
      ',',
    ]);
    expect(formatCombo('Alt+Digit2', false)).toEqual(['Alt', '2']);
    expect(formatCombo('Alt+F2', false)).toEqual(['Alt', 'F2']);
  });

  it('shows a ⌃ combo saved on macOS as Ctrl elsewhere', () => {
    expect(formatCombo('Ctrl+KeyJ', false)).toEqual(['Ctrl', 'J']);
  });
});

describe('findComboProblem', () => {
  it('accepts a free combo with a modifier', () => {
    expect(
      findComboProblem('Alt+KeyS', 'globalSearch', DEFAULTS, false),
    ).toBeNull();
  });

  it('requires Ctrl, Alt or ⌘', () => {
    expect(
      findComboProblem('Shift+KeyS', 'globalSearch', DEFAULTS, false),
    ).toEqual({ problem: 'needsModifier' });
  });

  it('rejects combos the browser or editing keeps', () => {
    for (const combo of ['Mod+KeyC', 'Mod+KeyW', 'Mod+Shift+KeyT']) {
      expect(findComboProblem(combo, 'globalSearch', DEFAULTS, true)).toEqual({
        problem: 'reserved',
      });
    }
  });

  it('names the shortcut that already uses the combo', () => {
    expect(
      findComboProblem('Alt+KeyL', 'globalSearch', DEFAULTS, false),
    ).toEqual({ conflictWith: 'globalLockScreen', problem: 'conflict' });
  });

  it('lets a shortcut keep its own combo', () => {
    expect(
      findComboProblem('Alt+KeyL', 'globalLockScreen', DEFAULTS, false),
    ).toBeNull();
  });

  it('treats a ⌃ combo saved on macOS as Ctrl when comparing elsewhere', () => {
    const bindings = { ...DEFAULTS, globalLogout: 'Ctrl+KeyJ' };
    expect(
      findComboProblem('Mod+KeyJ', 'globalSearch', bindings, false),
    ).toEqual({ conflictWith: 'globalLogout', problem: 'conflict' });
  });
});

describe('resolveBindings', () => {
  it('uses the saved combos', () => {
    expect(
      resolveBindings(
        { ...DEFAULTS, globalSearch: 'Alt+Shift+KeyF' },
        DEFAULTS,
        false,
      ),
    ).toEqual({ ...DEFAULTS, globalSearch: 'Alt+Shift+KeyF' });
  });

  it('falls back to the default for missing or invalid combos', () => {
    expect(
      resolveBindings(
        {
          globalLockScreen: 'Alt+',
          globalLogout: 42,
          globalSearch: 'Mod+KeyC',
        },
        DEFAULTS,
        false,
      ),
    ).toEqual(DEFAULTS);
    expect(resolveBindings(undefined, DEFAULTS, true)).toEqual(DEFAULTS);
  });

  it('writes saved combos in the canonical form for this system', () => {
    expect(
      resolveBindings(
        { ...DEFAULTS, globalSearch: 'Shift+Ctrl+KeyF' },
        DEFAULTS,
        false,
      ).globalSearch,
    ).toBe('Mod+Shift+KeyF');
  });
});
