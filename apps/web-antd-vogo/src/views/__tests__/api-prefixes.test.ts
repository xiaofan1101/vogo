import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('api route prefixes', () => {
  it('serves the admin app from /admin/ and sends admin requests through /api/v1', () => {
    const productionEnv = readSource('../../../.env.production');
    const developmentEnv = readSource('../../../.env.development');
    const viteConfig = readSource('../../../vite.config.ts');

    expect(productionEnv).toContain('VITE_BASE=/admin/');
    expect(productionEnv).toContain('VITE_GLOB_API_URL=/api/v1');
    expect(developmentEnv).toContain('VITE_BASE=/admin/');
    expect(developmentEnv).toContain('VITE_GLOB_API_URL=/api/v1');
    expect(viteConfig).toMatch(/['"]\/api['"]/);
    expect(viteConfig).not.toMatch(/['"]\/admin['"]/);
  });

  it('uses /api/v1 website endpoints without the portal namespace', () => {
    const portalApi = readSource('../../../../portal/src/api.ts');
    const portalViteConfig = readSource('../../../../portal/vite.config.ts');

    expect(portalApi).toMatch(
      /const API_BASE = import\.meta\.env\.VITE_API_BASE \|\| ['"]\/api\/v1['"];/,
    );
    expect(portalApi).toMatch(
      /const TENANT_ID = import\.meta\.env\.VITE_TENANT_ID \|\| (?:''|"");/,
    );
    expect(portalApi).toMatch(/withTenantQuery\(['"]\/cms\/home['"]\)/);
    expect(portalApi).toContain('withTenantBody(data)');
    expect(portalApi).toMatch(/['"]\/member\/login['"]/);
    expect(portalApi).not.toMatch(/\|\| ['"]default['"]/);
    expect(portalApi).not.toMatch(/['"]\/portal/);
    expect(portalViteConfig).toMatch(/['"]\/api['"]/);
    expect(portalViteConfig).not.toMatch(/['"]\/portal['"]/);
  });
});
