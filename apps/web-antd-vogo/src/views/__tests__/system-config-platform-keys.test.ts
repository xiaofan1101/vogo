import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import { isPlatformConfigKey, visibleConfigGroups } from '../system/config/platform-keys';

function field(key: string) {
  return { defaultValue: '', key, label: key, sort: 1, type: 'string' as const };
}

describe('platform-only system config', () => {
  it('matches the server platform config keys', () => {
    const source = readFileSync(
      join(process.cwd(), 'apps/server/internal/service/system/config/platform_keys.go'),
      'utf8',
    );
    const keys = [...source.matchAll(/^\t"([^"]+)":\s+\{\},$/gm)].map((match) => match[1]!);
    const prefixes = [
      ...(source.match(/platformConfigKeyPrefixes = \[\]string\{([^}]*)\}/)?.[1] ?? '').matchAll(
        /"([^"]+)"/g,
      ),
    ].map((match) => match[1]!);
    expect(keys.length).toBeGreaterThan(0);
    expect(prefixes.length).toBeGreaterThan(0);
    for (const key of keys) expect(isPlatformConfigKey(key)).toBe(true);
    for (const prefix of prefixes) expect(isPlatformConfigKey(`${prefix}endpoint`)).toBe(true);
    expect(isPlatformConfigKey('upload.maxSizeMb')).toBe(false);
  });

  it('hides platform-only fields and empty groups from tenants', () => {
    const groups = [
      {
        fields: [field('upload.driver'), field('upload.maxSizeMb')],
        groupName: 'upload',
        title: '',
      },
      { fields: [field('upload.s3.endpoint')], groupName: 'object-storage', title: '' },
    ];
    expect(visibleConfigGroups(groups, false)).toEqual([
      { fields: [field('upload.maxSizeMb')], groupName: 'upload', title: '' },
    ]);
    expect(visibleConfigGroups(groups, true)).toEqual(groups);
  });

  it('renders only the groups visible to the current tenant', () => {
    const source = readFileSync(
      join(process.cwd(), 'apps/web-antd-vogo/src/views/system/config/index.vue'),
      'utf8',
    );
    expect(source).toContain('visibleConfigGroups(allConfigGroups.value, isPlatformTenant.value)');
  });
});
