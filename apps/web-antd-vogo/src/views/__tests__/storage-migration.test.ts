import type { StorageConfigApi } from '#/api/system/storage-config';

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { formatFileSize } from '#/utils/format-file-size';

import {
  canMigrateFrom,
  migrationPercent,
  migrationTargets,
} from '../system/storage-config/storage-migration';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

const configs = [
  { id: '1', isDefault: true, status: 1 },
  { id: '2', isDefault: false, status: 1 },
  { id: '3', isDefault: false, status: 2 },
] as StorageConfigApi.Item[];

describe('storage usage and migration', () => {
  it('formats file sizes', () => {
    expect(formatFileSize(512)).toBe('512 B');
    expect(formatFileSize(1536)).toBe('1.50 KB');
    expect(formatFileSize(5 * 1024 * 1024)).toBe('5.00 MB');
  });

  it('migrates only files of non-default configs onto other enabled configs', () => {
    expect(canMigrateFrom(configs[0]!, 3)).toBe(false);
    expect(canMigrateFrom(configs[1]!, 0)).toBe(false);
    expect(canMigrateFrom(configs[2]!, 3)).toBe(true);
    expect(migrationTargets(configs, '3').map((item) => item.id)).toEqual(['1', '2']);
  });

  it('reports progress over handled files', () => {
    expect(migrationPercent({ failedCount: 1, migratedCount: 3, totalCount: 8 })).toBe(50);
    expect(migrationPercent({ failedCount: 0, migratedCount: 0, totalCount: 0 })).toBe(100);
  });

  it('starts migrations and shows their progress on the storage page', () => {
    const api = readSource('../../api/system/storage-config.ts');
    const page = readSource('../system/storage-config/index.vue');
    expect(api).toContain("'/admin/storage-config/migrate'");
    expect(api).toContain("'/admin/storage-config/usage'");
    expect(page).toContain('v-access:code="\'system:storage-config:migrate\'"');
    expect(page).toContain('<StorageMigrations');
  });

  it('lets an administrator stop a running migration', () => {
    const api = readSource('../../api/system/storage-config.ts');
    const migrations = readSource('../system/storage-config/migrations.vue');
    expect(api).toContain("'/admin/storage-config/migrations/stop'");
    expect(migrations).toContain('stopStorageMigrationApi(item.id)');
    expect(migrations).toContain('v-access:code="\'system:storage-config:migrate\'"');
  });
});
