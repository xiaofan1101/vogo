import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

function leafKeys(value: unknown, prefix = ''): string[] {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return [prefix];
  return Object.entries(value).flatMap(([key, item]) =>
    leafKeys(item, prefix ? `${prefix}.${key}` : key),
  );
}

describe('agent manager architecture contract', () => {
  it('uses dedicated APIs and four nested management pages', () => {
    const api = source('src/api/agent-manager/index.ts');
    for (const endpoint of [
      '/environments',
      '/nodes',
      '/configurations',
      '/certificate-authorities',
      '/diagnostics',
      '/connections',
    ]) {
      expect(api).toContain(endpoint);
    }
    const route = source('src/router/routes/modules/agent-manager.ts');
    expect(route).toContain("path: '/agent-manager'");
    for (const child of ['environments', 'nodes', 'configuration', 'diagnostics']) {
      expect(route).toContain(`path: '/agent-manager/${child}'`);
      expect(route).toContain(`#/views/agent-manager/${child}/index.vue`);
      expect(source(`src/views/agent-manager/${child}/index.vue`)).toContain('defineOptions');
    }
  });

  it('uses explicit platform tenant APIs without exposing tenant selection to tenant admins', () => {
    const api = source('src/api/agent-manager/index.ts');
    const environments = source('src/views/agent-manager/environments/index.vue');
    const userTypes = source('../../packages/types/src/user.ts');

    expect(api).toContain("const platformPrefix = '/admin/platform/agent-manager'");
    expect(api).toContain('getPlatformTenantOptionsApi');
    expect(api).toContain('getPlatformRuntimeEnvironmentsApi');
    expect(api).toContain('savePlatformRuntimeEnvironmentApi');
    expect(environments).toContain("userStore.userInfo?.tenantId === 'default'");
    expect(environments).toContain('v-if="isPlatformTenant"');
    expect(environments).toContain('getPlatformTenantOptionsApi');
    expect(environments).toContain('getRuntimeEnvironmentsApi');
    expect(userTypes).toContain('tenantId: string');
  });

  it('models six isolated channels and scopes live connections by environment', () => {
    const api = source('src/api/agent-manager/index.ts');
    const page = source('src/views/agent-manager/nodes/index.vue');
    for (const channel of ['config', 'control', 'diagnostic', 'log', 'report', 'task']) {
      expect(api).toContain(`'${channel}'`);
    }
    expect(page).toContain('agent-manager:connection:list');
    expect(page).toContain('`${item.environmentId}:${item.agentType}:${item.agentId}`');
    expect(page).toContain('total: 6');
  });

  it('keeps CA private keys write-only and one-time node secrets ephemeral', () => {
    const configuration = source('src/views/agent-manager/configuration/index.vue');
    const nodes = source('src/views/agent-manager/nodes/index.vue');
    expect(configuration).toContain('privateKeyPem');
    expect(configuration).toContain('certificatePem');
    expect(configuration).not.toContain('record.privateKeyPem');
    expect(configuration).not.toContain('privateKeyCiphertext');
    expect(nodes).toContain('credentialResult.value = undefined');
    expect(nodes).toContain('certificateResult.value = undefined');
    expect(nodes).toContain('agent-manager.nodes.secretOnce');
    expect(nodes).toContain('agent-manager.nodes.certificateOnce');
  });

  it('wires configuration acknowledgement and performance diagnostics UI contracts', () => {
    const api = source('src/api/agent-manager/index.ts');
    const configuration = source('src/views/agent-manager/configuration/index.vue');
    const diagnostics = source('src/views/agent-manager/diagnostics/index.vue');
    expect(api).toContain('configRevision: string');
    expect(configuration).toContain('diagnosticIntervalSeconds');
    expect(configuration).toContain('diagnosticRetentionDays');
    for (const metric of [
      'cpuPercent',
      'memoryBytes',
      'runningTasks',
      'queueDepth',
      'deadLetterItems',
      'websocketRttMs',
    ]) {
      expect(api).toContain(metric);
      expect(diagnostics).toContain(metric);
    }
  });

  it('configures every supported KMS provider and authentication method in the UI', () => {
    const api = source('src/api/agent-manager/index.ts');
    const editor = source('src/views/agent-manager/configuration/secret-settings-editor.vue');
    const options = source('src/views/agent-manager/configuration/secret-setting-options.ts');
    const configuration = source('src/views/agent-manager/configuration/index.vue');
    for (const provider of ['plaintext', 'aws', 'gcp', 'azure', 'alibaba', 'tencent', 'huawei']) {
      expect(options).toContain(`'${provider}'`);
    }
    for (const method of [
      'static',
      'profile',
      'web_identity',
      'assume_role',
      'credentials_json',
      'client_secret',
      'client_certificate',
      'workload_identity',
      'managed_identity',
      'azure_cli',
      'azure_developer_cli',
      'azure_powershell',
      'access_key',
      'sts',
      'ram_role_arn',
      'oidc_role_arn',
      'ecs_ram_role',
      'credentials_uri',
      'cvm_role',
      'role_arn',
      'metadata',
      'pod_identity',
    ]) {
      expect(options).toContain(`'${method}'`);
    }
    expect(api).toContain('secretSettings: SecretSetting[]');
    expect(api).toContain('authConfig?: Record<string, string>');
    expect(editor).toContain('agent-manager.secret.plaintextHint');
    expect(editor).toContain('agent-manager.secret.defaultAuthHint');
    expect(configuration).toContain('SecretSettingsEditor');
    expect(configuration).toContain('validateSecretSettings');
  });

  it('loads configuration and CA tabs only for authorized consumers', () => {
    const configuration = source('src/views/agent-manager/configuration/index.vue');
    expect(configuration).toContain('canViewConfigurations');
    expect(configuration).toContain('canViewAuthorities');
    expect(configuration).toContain('canViewPage');
    expect(configuration).toContain('canViewConfigurations.value ? loadConfigurations()');
    expect(configuration).toContain('canViewAuthorities.value ? loadAuthorities()');
  });

  it('ships matching complete Chinese and English catalogs', () => {
    const zh = JSON.parse(source('src/locales/langs/zh-CN/agent-manager.json'));
    const en = JSON.parse(source('src/locales/langs/en-US/agent-manager.json'));
    expect(leafKeys(zh).sort()).toEqual(leafKeys(en).sort());
    expect(JSON.stringify(en)).not.toMatch(/[\u3400-\u9fff]/);
    expect(en.title).toBe('Agent Management');
  });
});
