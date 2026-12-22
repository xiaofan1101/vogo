import { describe, expect, it } from 'vitest';

import { $t } from '#/locales';

import { dictTransferFileName, parseDictTransfer } from '../dict-transfer';

describe('dictionary import files', () => {
  it('reads an exported dictionary file', () => {
    const file = JSON.stringify({
      dictionaries: [{ items: [{ label: 'A', value: 'a' }], name: '示例', type: 'demo' }],
    });

    expect(parseDictTransfer(file).dictionaries[0]?.items[0]?.value).toBe('a');
  });

  it('rejects files that are not dictionary exports', () => {
    const invalidFile = $t('system.texts.dictImportInvalidFile');
    expect(() => parseDictTransfer('not json')).toThrow(invalidFile);
    expect(() => parseDictTransfer('{"items":[]}')).toThrow(invalidFile);
    expect(() => parseDictTransfer('{"dictionaries":[]}')).toThrow(invalidFile);
  });

  it('names export files by time', () => {
    expect(dictTransferFileName(new Date(2026, 9, 26, 8, 5, 9))).toBe(
      'dictionaries-20261026-080509.json',
    );
  });
});
