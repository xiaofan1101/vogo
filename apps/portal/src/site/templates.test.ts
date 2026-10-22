import { describe, expect, it } from 'vitest';

import { resolveBrandColor, resolveTemplate } from './templates';

describe('site template resolution', () => {
  it('uses the configured template unless a valid preview overrides it', () => {
    expect(resolveTemplate('gradient', null)).toBe('gradient');
    expect(resolveTemplate('gradient', 'midnight')).toBe('midnight');
    expect(resolveTemplate('gradient', 'dark')).toBe('gradient');
    expect(resolveTemplate('x', 'y')).toBe('clean');
    expect(resolveTemplate(undefined, null)).toBe('clean');
  });

  it('falls back to the template brand color for empty or invalid values', () => {
    expect(resolveBrandColor('', 'midnight')).toBe('#10b981');
    expect(resolveBrandColor('#ABCDEF', 'clean')).toBe('#ABCDEF');
    expect(resolveBrandColor('red', 'gradient')).toBe('#6d28d9');
    expect(resolveBrandColor(undefined, 'clean')).toBe('#1d4ed8');
  });
});
