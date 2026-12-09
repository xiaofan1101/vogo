import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('dictionary item drawer', () => {
  it('checks dictionary item fields against the dictionary item resource', () => {
    expect(readSource('../data.vue')).toContain("useFieldAccess('system:dict-data')");
  });
});
