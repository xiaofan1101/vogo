import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it, vi } from 'vitest';

import { configChangeValue } from '../system/config/config-change-value';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('config change history', () => {
  it('shows a missing value as the default or platform value', () => {
    expect(configChangeValue(null)).toBe('system.texts.configNotCustomized');
    expect(configChangeValue('')).toBe('');
    expect(configChangeValue('5')).toBe('5');
  });

  it('shows only whether a secret was set, never its content', () => {
    expect(configChangeValue('', true)).toBe('system.texts.secretConfigured');
    expect(configChangeValue(null, true)).toBe('system.texts.secretNotSet');
  });

  it('opens the change history from the settings page', () => {
    const api = readSource('../../api/system/config.ts');
    const page = readSource('../system/config/index.vue');
    expect(api).toContain("'/admin/config/changes'");
    expect(page).toContain('<ConfigChanges');
    expect(page).toContain("$t('system.texts.configChanges')");
  });
});
