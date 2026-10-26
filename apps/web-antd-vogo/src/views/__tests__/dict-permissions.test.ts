import { describe, expect, it } from 'vitest';

import { dictItemActions, dictTypeActions } from '../system/dict/dict-permissions';

describe('dictionary actions', () => {
  it('keeps built-in dictionaries and inherited platform dictionaries intact', () => {
    expect(dictTypeActions({})).toEqual({
      delete: true,
      edit: true,
      editCode: true,
      export: true,
      toggle: true,
    });
    expect(dictTypeActions({ isBuiltin: true })).toEqual({
      delete: false,
      edit: true,
      editCode: false,
      export: true,
      toggle: false,
    });
    expect(dictTypeActions({ inherited: true })).toEqual({
      delete: false,
      edit: false,
      editCode: false,
      export: false,
      toggle: false,
    });
  });

  it('lets built-in dictionaries change only how their items look', () => {
    expect(dictItemActions({})).toEqual({
      add: true,
      delete: true,
      edit: true,
      editValue: true,
      toggle: true,
    });
    expect(dictItemActions({ builtin: true })).toEqual({
      add: false,
      delete: false,
      edit: true,
      editValue: false,
      toggle: false,
    });
    expect(dictItemActions({ inherited: true })).toEqual({
      add: false,
      delete: false,
      edit: false,
      editValue: false,
      toggle: false,
    });
  });
});
