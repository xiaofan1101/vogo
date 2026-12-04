import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function routePath(relativePath: string) {
  return join(process.cwd(), 'apps/web-antd-vogo/src/views/__tests__', relativePath);
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), 'utf8');
}

describe('config menu separation', () => {
  it('keeps system and app config separate from the tenant config center', () => {
    const systemRoute = readSource('../../router/routes/modules/system.ts');
    const systemConfigPage = readSource('../system/config/index.vue');
    const systemConfigApi = readSource('../../api/system/config.ts');
    const systemConfigLabels = readSource('../system/config/config-labels.ts');

    expect(systemRoute).toContain("title: 'navigation.ConfigManagement'");
    expect(systemConfigLabels).toContain("'system.texts.basicConfiguration'");
    expect(systemConfigLabels).toContain("'system.texts.securityPolicy'");
    expect(systemConfigLabels).toContain("'system.texts.loginAuthorization'");
    expect(systemConfigLabels).toContain("'system.texts.uploadConfiguration'");
    expect(systemConfigLabels).toContain("'system.texts.auditConfiguration'");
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
    expect(systemConfigPage).not.toContain('xl:grid-cols-2');
    expect(systemConfigApi).toContain("'/admin/config/settings'");
    expect(systemConfigApi).not.toContain('/admin/config/center');
    expect(systemConfigPage).not.toContain("'system.texts.addConfiguration'");
    expect(systemConfigPage).not.toContain("'system.texts.deleteConfiguration'");
    expect(systemConfigPage).not.toContain('dataIndex: "key"');
    expect(systemConfigPage).not.toContain('高级配置项');
    // 病毒扫描设置由服务端定义（上传配置），页面只按配置值提醒扫描上限，不能写死扫描的表单项。
    expect(systemConfigPage).not.toContain("'upload.antivirus.address'");
    expect(systemConfigPage).not.toContain('ClamAV');
    expect(systemConfigPage).not.toContain('upload.scan.clamav');

    expect(existsSync(routePath('../../router/routes/modules/config-center.ts'))).toBe(true);
    // 应用配置管理已删除；app_config 表只作为平台内部存储保留。
    expect(existsSync(routePath('../../api/system/app-config.ts'))).toBe(false);
    expect(existsSync(routePath('../system/app-config/index.vue'))).toBe(false);

    const sharedSql = readSource('../../../../../apps/server/manifest/sql/shared.sql');

    expect(systemRoute).not.toContain("path: '/system/app-config'");
    // 系统配置项不预置记录，没有记录时读取服务端定义里的默认值。
    expect(sharedSql).not.toContain("'auth.accessTokenExpireMinutes'");
    // 存储位置与凭据移到平台存储配置，系统配置不再保存。
    expect(sharedSql).not.toContain("'upload.localPath'");
    expect(sharedSql).not.toContain("'upload.s3.endpoint'");
    expect(sharedSql).toContain('CREATE TABLE shared.app_config');
    expect(sharedSql).toContain('uk_app_config_key ON shared.app_config USING btree (config_key)');
    expect(sharedSql).toContain('CREATE TABLE shared.config_app');
    expect(sharedSql).toContain('CREATE TABLE shared.config_namespace');
    expect(sharedSql).toContain('CREATE TABLE shared.config_release');
    expect(sharedSql).toContain('idx_config_app_tenant_id');
    expect(sharedSql).toContain('tenant_isolation_config_app');
    expect(sharedSql).not.toContain("'/system/app-config'");
    expect(sharedSql).not.toContain("'system:app-config:list'");
    expect(sharedSql).toContain("'ConfigCenter', '配置中心', '/config-center'");
    expect(sharedSql).toContain("'/config-center/config'");
    expect(sharedSql).toContain("'config-center:app:list'");
    expect(sharedSql).not.toContain('病毒扫描');
    expect(sharedSql).not.toContain('ClamAV');
    expect(sharedSql).not.toContain('upload.scan.clamav');

    const configCenterRoute = readSource('../../router/routes/modules/config-center.ts');
    const configCenterApi = readSource('../../api/config-center/index.ts');
    const configCenterConfigPage = [
      'index.vue',
      'components/shared-namespace-dialog.vue',
      'components/publish-dialog.vue',
      'components/namespace-editor.vue',
    ]
      .map((file) => readSource(`../config-center/config/${file}`))
      .join('\n');
    const configCenterReleasePage = readSource('../config-center/releases/index.vue');
    const configCenterInstancesPage = readSource('../config-center/instances/index.vue');
    const clientApi = readSource('../../../../../apps/server/api/api/config/v1/config.go');

    expect(configCenterRoute).toContain("title: 'navigation.ConfigCenter'");
    expect(configCenterRoute).toContain("path: '/config-center/config'");
    expect(configCenterRoute).toContain("path: '/config-center/releases'");
    expect(configCenterRoute).toContain("path: '/config-center/instances'");
    expect(configCenterApi).toContain("const base = '/admin/config-center'");
    expect(configCenterConfigPage).toContain('ConfigCenterConfig');
    expect(configCenterConfigPage).toContain("'config-center.config.linkSharedNamespace'");
    expect(configCenterConfigPage).toContain("'config-center.config.grayRelease'");
    expect(configCenterConfigPage).not.toContain(':image="null"');
    expect(configCenterReleasePage).toContain('ConfigCenterRelease');
    expect(configCenterReleasePage).toContain("'config-center.releases.approveAndPublish'");
    expect(configCenterInstancesPage).toContain('ConfigCenterInstances');
    expect(configCenterInstancesPage).toContain('getConfigInstancesApi');
    expect(clientApi).toContain('/configs/{appId}/{cluster}/{namespace}');
    expect(clientApi).toContain('/configfiles/{format}/{appId}/{cluster}/{namespace}');
    expect(clientApi).toContain('/notifications/v2');
    expect(clientApi).not.toContain('/config/configurations');
  });

  it('creates namespaces from the selected cluster context', () => {
    const configCenterApi = readSource('../../api/config-center/index.ts');
    const configCenterConfigPage = [
      'index.vue',
      'components/shared-namespace-dialog.vue',
      'components/publish-dialog.vue',
      'components/namespace-editor.vue',
    ]
      .map((file) => readSource(`../config-center/config/${file}`))
      .join('\n');

    expect(configCenterApi).toMatch(/interface NamespaceSaveInput \{[^}]*clusterId: string;/s);
    expect(configCenterApi).not.toMatch(/interface NamespaceSaveInput \{[^}]*appId:/s);
    expect(configCenterConfigPage).toContain(':disabled="!selectedCluster"');
    expect(configCenterConfigPage).toContain(':label="$t(\'config-center.config.location\')"');
    expect(configCenterConfigPage).toContain('namespaceParentLabel');
    expect(configCenterConfigPage).toContain('const clusterId = props.cluster?.id');
    expect(configCenterConfigPage).toContain('clusterId,');
    expect(configCenterConfigPage).not.toContain('appId: selectedAppId.value,\n        clusterId');
  });
});
