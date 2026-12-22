import type { MenuTitles, MenuTitleSource } from '#/router/menu-titles';

import { describe, expect, it, vi } from 'vitest';

import { createMenuTitleAdapter } from '../menu-title-adapter';

const noResource = async () => null;

function sourceWith(next: MenuTitles | null) {
  let shown: MenuTitles = new Map([['UserManagement', '用户管理']]);
  const apply = vi.fn((titles: MenuTitles) => {
    shown = new Map([...shown, ...titles]);
  });
  const load = vi.fn(async () => next);
  const source: MenuTitleSource = {
    apply,
    load,
    snapshot: vi.fn(
      (names: Iterable<string>) => new Map([...names].map((name) => [name, shown.get(name) ?? ''])),
    ),
  };
  return { apply, load, shown: () => shown, source };
}

describe('menu titles in a language switch', () => {
  it('loads the titles for the target language and applies them with the switch', async () => {
    const { apply, load, shown, source } = sourceWith(new Map([['UserManagement', 'Users']]));
    const snapshot = await createMenuTitleAdapter(() => source).prepare(noResource, 'en-US');

    expect(load).toHaveBeenCalledWith('en-US');
    expect(apply).not.toHaveBeenCalled();
    snapshot().apply();
    expect(shown().get('UserManagement')).toBe('Users');
  });

  it('puts the previous titles back when the switch is rolled back', async () => {
    const { shown, source } = sourceWith(new Map([['UserManagement', 'Users']]));
    const update = (await createMenuTitleAdapter(() => source).prepare(noResource, 'en-US'))();

    update.apply();
    update.restore();

    expect(shown().get('UserManagement')).toBe('用户管理');
  });

  it('changes nothing when the titles cannot be loaded or no menu exists yet', async () => {
    const { apply, source } = sourceWith(null);
    (await createMenuTitleAdapter(() => source).prepare(noResource, 'en-US'))().apply();
    expect(apply).not.toHaveBeenCalled();

    const update = (await createMenuTitleAdapter(() => undefined).prepare(noResource, 'en-US'))();
    expect(() => update.apply()).not.toThrow();
  });
});
