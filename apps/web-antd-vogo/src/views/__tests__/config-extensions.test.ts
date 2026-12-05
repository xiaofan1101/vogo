import { describe, expect, it } from 'vitest';

import { normalizeExtensions, splitExtensions } from '../system/config/extensions';

describe('allowed upload extensions', () => {
  it('splits the saved value into extensions', () => {
    expect(splitExtensions('.jpg, .PNG,,pdf')).toEqual(['.jpg', '.png', '.pdf']);
    expect(splitExtensions('')).toEqual([]);
  });

  it('normalizes typed or pasted tags and sets the invalid ones aside', () => {
    expect(normalizeExtensions(['PDF', '.docx', '.pdf', ' zip ', '.tar.gz', '*', 'a b'])).toEqual({
      invalid: ['.tar.gz', '*', 'a b'],
      valid: ['.pdf', '.docx', '.zip'],
    });
  });
});
