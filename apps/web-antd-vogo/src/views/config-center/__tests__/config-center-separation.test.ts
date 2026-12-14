import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function routePath(relativePath: string) {
  return join(process.cwd(), 'apps/web-antd-vogo/src/views/config-center/__tests__', relativePath);
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), 'utf8');
}

describe('config menu separation', () => {
  it('keeps system and app config separate from the tenant config center', () => {
    const systemRoute = readSource('../../../router/routes/modules/system.ts');
    const systemConfigPage = readSource('../../system/config/index.vue');
    const systemConfigApi = readSource('../../../api/system/config.ts');

    expect(systemRoute).toContain("title: 'navigation.ConfigManagement'");
    expect(systemConfigPage).toContain('configGroups');
    expect(systemConfigPage).toContain(
      "'system.texts.systemConfigurationAffectsPlatformBehaviorConfirmEachSettingBeforeSaving'",
    );
    expect(systemConfigPage).toContain('activeGroupKey');
    expect(systemConfigPage).toContain('system-config-tabs');
    expect(systemConfigPage).toContain('isDirty');
    expect(systemConfigPage).toContain('onBeforeRouteLeave');
    expect(systemConfigPage).toContain('beforeunload');
    expect(systemConfigPage).toContain("'system.texts.thereAreUnsavedChanges'");
    expect(systemConfigPage).toContain(
      "'system.texts.unsavedChangesWillBeLostAfterLeavingSaveFirstOrConfirmThatYouWantToLeave'",
    );
    expect(systemConfigPage).toContain('saveAllGroups');
    expect(systemConfigApi).toContain("'/admin/config/settings'");

    expect(existsSync(routePath('../../../router/routes/modules/config-center.ts'))).toBe(true);

    const sharedSql = readSource('../../../../../server/manifest/sql/shared.sql');

    expect(sharedSql).toContain('CREATE TABLE shared.config_app');
    expect(sharedSql).toContain('CREATE TABLE shared.config_namespace');
    expect(sharedSql).toContain('CREATE TABLE shared.config_release');
    expect(sharedSql).toContain('CONSTRAINT config_app_pkey PRIMARY KEY (tenant_id, id)');
    expect(sharedSql).toContain('tenant_isolation_config_app');
    expect(sharedSql).toContain("'ConfigCenter', 'menu.seed.ConfigCenter', '/config-center'");
    expect(sharedSql).toContain("'/config-center/config'");
    expect(sharedSql).toContain("'config-center:app:list'");

    const configCenterRoute = readSource('../../../router/routes/modules/config-center.ts');
    const configCenterApi = readSource('../../../api/config-center/index.ts');
    const configCenterConfigPage = [
      'index.vue',
      'components/shared-namespace-dialog.vue',
      'components/publish-dialog.vue',
    ]
      .map((file) => readSource(`../config/${file}`))
      .join('\n');
    const configCenterReleasePage = readSource('../releases/index.vue');
    const configCenterInstancesPage = readSource('../instances/index.vue');
    const clientApi = readSource('../../../../../server/api/api/config/v1/config.go');

    expect(configCenterRoute).toContain("title: 'navigation.ConfigCenter'");
    expect(configCenterRoute).toContain("path: '/config-center/config'");
    expect(configCenterRoute).toContain("path: '/config-center/releases'");
    expect(configCenterRoute).toContain("path: '/config-center/instances'");
    expect(configCenterApi).toContain("const base = '/admin/config-center'");
    expect(configCenterConfigPage).toContain('ConfigCenterConfig');
    expect(configCenterConfigPage).toContain("'config-center.config.linkSharedNamespace'");
    expect(configCenterConfigPage).toContain("'config-center.config.grayRelease'");
    expect(configCenterReleasePage).toContain('ConfigCenterRelease');
    expect(configCenterReleasePage).toContain("'config-center.releases.approveAndPublish'");
    expect(configCenterInstancesPage).toContain('ConfigCenterInstances');
    expect(configCenterInstancesPage).toContain('getConfigInstancesApi');
    expect(clientApi).toContain('/configs/{appId}/{cluster}/{namespace}');
    expect(clientApi).toContain('/configfiles/{format}/{appId}/{cluster}/{namespace}');
    expect(clientApi).toContain('/notifications/v2');
  });
});
