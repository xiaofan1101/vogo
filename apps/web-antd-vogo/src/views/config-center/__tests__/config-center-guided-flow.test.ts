import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function sourcePath(relativePath: string) {
  return join(process.cwd(), 'apps/web-antd-vogo/src/views/config-center/__tests__', relativePath);
}

function readPageSource() {
  return ['index.vue', 'use-config-workspace.ts', 'components/shared-namespace-dialog.vue']
    .map((file) => readFileSync(sourcePath(`../config/${file}`), 'utf8'))
    .join('\n');
}

function readRouteSource() {
  return readFileSync(sourcePath('../../../router/routes/modules/config-center.ts'), 'utf8');
}

describe('config center guided creation flow', () => {
  it('starts from an explicit application catalog', () => {
    const pageSource = readPageSource();

    expect(pageSource).toContain('class="app-catalog"');
    expect(pageSource).toContain("'config-center.config.applications'");
    expect(pageSource).toContain("'config-center.config.createApplication'");
    expect(pageSource).toContain("'config-center.config.enterConfiguration'");
    expect(pageSource).toContain('route.query.appId');
    expect(pageSource).toContain('watch(routeAppId, syncWorkspaceFromRoute)');
    expect(pageSource).toContain(':custom-row="appRowProps"');
    expect(pageSource).toContain('@click.stop="enterApp(record)"');
  });

  it('uses one tab while route state distinguishes the application workspace', () => {
    const routeSource = readRouteSource();

    expect(routeSource).toContain('fullPathKey: false');
  });

  it('keeps application context separate from namespace editing', () => {
    const pageSource = readPageSource();

    expect(pageSource).toContain("'config-center.config.backToApplications'");
    expect(pageSource).toContain("'config-center.config.environmentsClusters'");
    expect(pageSource).toContain("'config-center.config.createNamespace'");
    expect(pageSource).toContain("'config-center.config.createFirstNamespace'");
    expect(pageSource).toContain("'config-center.config.addFirstConfig'");
    expect(pageSource).toContain('class="delete-namespace-action"');
    expect(pageSource).toContain("'config-center.config.sharedNamespaceDescription'");
  });
});
