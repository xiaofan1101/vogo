import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function routePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), 'utf8');
}

describe('config menu separation', () => {
  it('keeps system and app config separate from the tenant config center', () => {
    const systemRoute = readSource('../../router/routes/modules/system.ts');
    const systemConfigPage = readSource('../system/config/index.vue');
    const systemConfigApi = readSource('../../api/system/config.ts');

    expect(systemRoute).toContain("title: '系统配置'");
    expect(systemConfigPage).toContain('系统配置');
    expect(systemConfigPage).toContain('基础配置');
    expect(systemConfigPage).toContain('安全策略');
    expect(systemConfigPage).toContain('登录授权');
    expect(systemConfigPage).toContain('上传配置');
    expect(systemConfigPage).toContain('对象存储');
    expect(systemConfigPage).toContain('审计配置');
    expect(systemConfigPage).toContain('configGroups');
    expect(systemConfigPage).toContain('使用须知');
    expect(systemConfigPage).toContain('activeGroupKey');
    expect(systemConfigPage).toContain('system-config-tabs');
    expect(systemConfigPage).toContain('isDirty');
    expect(systemConfigPage).toContain('onBeforeRouteLeave');
    expect(systemConfigPage).toContain('beforeunload');
    expect(systemConfigPage).toContain('有未保存的修改');
    expect(systemConfigPage).toContain('离开后未保存修改将失效');
    expect(systemConfigPage).toContain('saveAllGroups');
    expect(systemConfigPage).not.toContain('xl:grid-cols-2');
    expect(systemConfigApi).toContain('"/admin/config/list"');
    expect(systemConfigApi).not.toContain('/admin/config/center');
    expect(systemConfigPage).not.toContain('新增配置');
    expect(systemConfigPage).not.toContain('删除配置');
    expect(systemConfigPage).not.toContain('dataIndex: "key"');
    expect(systemConfigPage).not.toContain('高级配置项');
    expect(systemConfigPage).not.toContain('病毒扫描');
    expect(systemConfigPage).not.toContain('ClamAV');
    expect(systemConfigPage).not.toContain('upload.scan.clamav');

    expect(existsSync(routePath('../../router/routes/modules/config-center.ts'))).toBe(true);
    expect(existsSync(routePath('../../api/system/app-config.ts'))).toBe(true);
    expect(existsSync(routePath('../system/app-config/index.vue'))).toBe(true);

    const appConfigApi = readSource('../../api/system/app-config.ts');
    const appConfigPage = readSource('../system/app-config/index.vue');
    const appConfigTable = readSource('../system/app-config/components/app-config-table.vue');
    const sharedSql = readSource('../../../../../apps/server/manifest/sql/shared.sql');

    expect(systemRoute).toContain("title: '应用配置'");
    expect(systemRoute).toContain("path: '/system/app-config'");
    expect(appConfigApi).toContain('"/admin/app-config/list"');
    expect(appConfigApi).toContain('"/admin/app-config/edit"');
    expect(appConfigApi).toContain('configKey: string');
    expect(appConfigApi).not.toContain('appCode');
    expect(appConfigApi).not.toContain('namespace:');
    expect(appConfigApi).not.toContain('namespace?:');
    expect(appConfigApi).not.toContain('name:');
    expect(appConfigPage).toContain('<AppConfigTable');
    expect(appConfigTable).not.toContain('应用编码');
    expect(appConfigTable).not.toContain('命名空间');
    expect(appConfigTable).not.toContain('配置名称');
    expect(appConfigTable).toContain('配置键');
    expect(sharedSql).toContain("'auth.accessTokenExpireMinutes'");
    expect(sharedSql).toContain("'upload.localPath'");
    expect(sharedSql).toContain("'upload.s3.endpoint'");
    expect(sharedSql).toContain('CREATE TABLE shared.app_config');
    expect(sharedSql).toContain('uk_app_config_key ON shared.app_config USING btree (config_key)');
    expect(sharedSql).toContain('CREATE TABLE shared.config_app');
    expect(sharedSql).toContain('CREATE TABLE shared.config_namespace');
    expect(sharedSql).toContain('CREATE TABLE shared.config_release');
    expect(sharedSql).toContain('idx_config_app_tenant_id');
    expect(sharedSql).toContain('tenant_isolation_config_app');
    expect(sharedSql).toContain("'AppConfigManagement', '应用配置', '/system/app-config'");
    expect(sharedSql).toContain("'system:app-config:list'");
    expect(sharedSql).toContain("'ConfigCenter', '配置中心', '/config-center'");
    expect(sharedSql).toContain("'/config-center/config'");
    expect(sharedSql).toContain("'config-center:app:list'");
    expect(sharedSql).not.toContain('病毒扫描');
    expect(sharedSql).not.toContain('ClamAV');
    expect(sharedSql).not.toContain('upload.scan.clamav');

    const configCenterRoute = readSource('../../router/routes/modules/config-center.ts');
    const configCenterApi = readSource('../../api/config-center/index.ts');
    const configCenterConfigPage = readSource('../config-center/config/index.vue');
    const configCenterReleasePage = readSource('../config-center/releases/index.vue');
    const configCenterAccessPage = readSource('../config-center/access/index.vue');
    const clientApi = readSource('../../../../../apps/server/api/api/config/v1/config.go');

    expect(configCenterRoute).toContain("title: '配置中心'");
    expect(configCenterRoute).toContain("path: '/config-center/config'");
    expect(configCenterRoute).toContain("path: '/config-center/releases'");
    expect(configCenterRoute).toContain("path: '/config-center/access'");
    expect(configCenterApi).toContain("const base = '/admin/config-center'");
    expect(configCenterConfigPage).toContain('ConfigCenterConfig');
    expect(configCenterConfigPage).toContain('共享命名空间');
    expect(configCenterConfigPage).toContain('灰度发布');
    expect(configCenterConfigPage).not.toContain(':image="null"');
    expect(configCenterReleasePage).toContain('ConfigCenterRelease');
    expect(configCenterReleasePage).toContain('通过发布申请');
    expect(configCenterAccessPage).toContain('ConfigCenterAccess');
    expect(configCenterAccessPage).toContain('令牌只显示这一次');
    expect(clientApi).toContain('/configs/{appId}/{cluster}/{namespace}');
    expect(clientApi).toContain('/configfiles/{format}/{appId}/{cluster}/{namespace}');
    expect(clientApi).toContain('/notifications/v2');
    expect(clientApi).not.toContain('/config/configurations');
  });

  it('creates namespaces from the selected cluster context', () => {
    const configCenterApi = readSource('../../api/config-center/index.ts');
    const configCenterConfigPage = readSource('../config-center/config/index.vue');

    expect(configCenterApi).toMatch(/interface NamespaceSaveInput \{[^}]*clusterId: string;/s);
    expect(configCenterApi).not.toMatch(/interface NamespaceSaveInput \{[^}]*appId:/s);
    expect(configCenterConfigPage).toContain(':disabled="!selectedCluster"');
    expect(configCenterConfigPage).toContain('label="所属位置"');
    expect(configCenterConfigPage).toContain('namespaceParentLabel');
    expect(configCenterConfigPage).toContain('const clusterId = selectedClusterId.value');
    expect(configCenterConfigPage).toContain('clusterId,');
    expect(configCenterConfigPage).not.toContain('appId: selectedAppId.value,\n        clusterId');
  });
});
