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
  it('provisions nodes by automatic configuration enrollment instead of node-page credentials', () => {
    const api = source('src/api/agent-manager/index.ts');
    const nodes = source('src/views/agent-manager/nodes/index.vue');
    const configuration = source('src/views/agent-manager/configuration/index.vue');

    expect(api).toContain('issueAgentEnrollmentTicketApi');
    expect(api).not.toContain('generateAgentNodeCredentialApi');
    expect(api).not.toContain('issueAgentNodeCertificateApi');
    expect(nodes).not.toContain('nodes/credential');
    expect(nodes).not.toContain('issueCertificate');
    expect(configuration).toContain('certificateValidityDays');
    expect(configuration).toContain('certificateAuthorityId');
    expect(configuration).toContain(':max="3650"');
  });

  it('keeps Task execution policy out of common Agent configuration', () => {
    const api = source('src/api/agent-manager/index.ts');
    const configuration = source('src/views/agent-manager/configuration/index.vue');
    for (const field of [
      'blockStrategy',
      'maxConcurrency',
      'routeStrategy',
      'settingsText',
      'trustedExecution',
    ]) {
      expect(configuration).not.toContain(field);
    }
    expect(api).not.toContain('trustedExecution: boolean');
  });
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
    expect(page).toContain(
      '`${item.environmentId}:${item.machineId}:${item.agentType}:${item.agentId}`',
    );
    expect(page).toContain('total: 6');
  });

  it('keeps CA private keys write-only and the displayed enrollment token ephemeral', () => {
    const configuration = source('src/views/agent-manager/configuration/index.vue');
    const nodes = source('src/views/agent-manager/nodes/index.vue');
    expect(configuration).toContain('privateKeyPem');
    expect(configuration).toContain('certificatePem');
    expect(configuration).not.toContain('record.privateKeyPem');
    expect(configuration).not.toContain('privateKeyCiphertext');
    expect(configuration).toContain("enrollmentTicket.value = ''");
    expect(configuration).toContain('agent-manager.configuration.enrollmentTicketOnce');
    expect(nodes).not.toContain('privateKeyPem');
    expect(nodes).not.toContain('bearerToken');
  });

  it('uses machine and agent instance identities and explicitly approves ticketless nodes', () => {
    const api = source('src/api/agent-manager/index.ts');
    const nodes = source('src/views/agent-manager/nodes/index.vue');
    expect(api).toContain('machineId: string');
    expect(api).toContain('approveAgentNodeApi');
    expect(nodes).toContain('agent-manager:node:approve');
    expect(nodes).toContain("record.status === 'pending'");
    expect(nodes).toContain('record.machineId');
  });

  it('wires configuration acknowledgement and performance diagnostics UI contracts', () => {
    const api = source('src/api/agent-manager/index.ts');
    const diagnostics = source('src/views/agent-manager/diagnostics/index.vue');
    expect(api).toContain('configRevision: string');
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
