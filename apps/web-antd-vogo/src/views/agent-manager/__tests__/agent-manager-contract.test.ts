import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

function configurationSource() {
  return [
    'index.vue',
    'components/configuration-editor.vue',
    'components/authority-editor.vue',
    'components/package-dialog.vue',
    'components/gateway-certificate-panel.vue',
  ]
    .map((file) => source(`src/views/agent-manager/configuration/${file}`))
    .join('\n');
}

function leafKeys(value: unknown, prefix = ''): string[] {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return [prefix];
  return Object.entries(value).flatMap(([key, item]) =>
    leafKeys(item, prefix ? `${prefix}.${key}` : key),
  );
}

describe('agent manager architecture contract', () => {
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

  it('models isolated channels and renders every connection reported by the Server', () => {
    const api = source('src/api/agent-manager/index.ts');
    const page = source('src/views/agent-manager/nodes/index.vue');
    for (const channel of ['config', 'control', 'diagnostic', 'log', 'report', 'task']) {
      expect(api).toContain(`'${channel}'`);
    }
    expect(page).toContain('agent-manager:connection:list');
    expect(page).toContain(
      `\`\${item.environmentId}:\${item.machineId}:\${item.agentType}:\${item.agentId}\``,
    );
    expect(page).toContain('connectionFor(record)?.channels.length');
    for (const field of [
      'capabilities',
      'certificateFingerprint',
      'connectedAt',
      'credentialExpiresAt',
      'lastSeenAt',
      'protocolVersion',
      'registeredAt',
      'remoteAddress',
      'serverNode',
    ]) {
      expect(page).toContain(field);
    }
  });

  it('keeps CA private keys write-only and enrollment bootstrap data bounded to downloads', () => {
    const api = source('src/api/agent-manager/index.ts');
    const configuration = configurationSource();
    const nodes = source('src/views/agent-manager/nodes/index.vue');
    expect(configuration).toContain('privateKeyPem');
    expect(configuration).toContain('certificatePem');
    expect(configuration).not.toContain('record.privateKeyPem');
    expect(configuration).not.toContain('privateKeyCiphertext');
    expect(configuration).toContain("activation: 'pending'");
    expect(api).toContain("activation: 'pending' | 'ticket'");
    expect(configuration).toContain('v-access:code="\'agent-manager:configuration:package\'"');
    expect(configuration).toContain('downloadFileFromBlob');
    expect(configuration).toContain('agent-manager.configuration.packageHint');
    expect(nodes).not.toContain('privateKeyPem');
    expect(nodes).not.toContain('bearerToken');
  });

  it('packages only tenant bootstrap data while keeping the SaaS gateway and trust root static', () => {
    const api = source('src/api/agent-manager/index.ts');
    const configuration = configurationSource();
    const zh = JSON.parse(source('src/locales/langs/zh-CN/agent-manager.json'));
    const en = JSON.parse(source('src/locales/langs/en-US/agent-manager.json'));

    expect(api).toContain(`\`\${prefix}/configurations/package\``);
    expect(configuration).not.toContain('packageForm.tenantId');
    expect(zh.configuration.packageHint).toContain('统一 SaaS 网关地址');
    expect(zh.configuration.packageHint).toContain('租户、运行环境');
    expect(en.configuration.packageHint).toContain('shared SaaS gateway');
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

  it('lets only platform administrators manage the Agent Gateway server certificate', () => {
    const api = source('src/api/agent-manager/index.ts');
    const configuration = configurationSource();
    const zh = JSON.parse(source('src/locales/langs/zh-CN/agent-manager.json'));
    const en = JSON.parse(source('src/locales/langs/en-US/agent-manager.json'));

    expect(api).toContain('PlatformGatewayCertificateStatus');
    expect(api).toContain('getPlatformGatewayCertificateApi');
    expect(api).toContain('savePlatformGatewayCertificateApi');
    expect(api).toContain(`\`\${platformPrefix}/gateway-certificate\``);
    expect(api).toContain(`\`\${platformPrefix}/gateway-certificate/save\``);
    expect(configuration).toContain("userStore.userInfo?.tenantId === 'default'");
    expect(configuration).toContain('canManageGatewayCertificate');
    expect(configuration).toContain('agent-manager.gatewayCertificate.fullchainRequirement');
    expect(configuration).toContain("gatewayCertificateForm.privateKeyPem = ''");
    expect(configuration).not.toContain('gatewayCertificate?.privateKeyPem');
    expect(configuration).toContain('saved.ready && saved.running');
    expect(configuration).toContain('gatewayCertificate.savedButInactive');
    expect(en.gatewayCertificate.savedButInactive).toContain('{reason}');
    expect(zh.gatewayCertificate.savedButInactive).toContain('{reason}');
    for (const key of [
      'certificate_missing',
      'certificate_unavailable',
      'gateway_disabled',
      'gateway_not_initialized',
      'gateway_not_running',
      'gateway_start_failed',
      'gateway_serve_failed',
      'gateway_context_closed',
    ]) {
      expect(zh.gatewayCertificate.reasons[key]).toBeTruthy();
      expect(en.gatewayCertificate.reasons[key]).toBeTruthy();
    }
    expect(en.gatewayCertificate.fullchainRequirement).toContain('Server root CA');
    expect(en.gatewayCertificate.fullchainRequirement).toContain('Agent binary');
  });

  it('ships matching complete Chinese and English catalogs', () => {
    const zh = JSON.parse(source('src/locales/langs/zh-CN/agent-manager.json'));
    const en = JSON.parse(source('src/locales/langs/en-US/agent-manager.json'));
    expect(leafKeys(zh).toSorted()).toEqual(leafKeys(en).toSorted());
    expect(JSON.stringify(en)).not.toMatch(/[\u3400-\u9FFF]/);
    expect(zh.title).toBe('Agent中心');
    expect(en.title).toBe('Agent Center');
    expect(zh.nodes.title).toBe('节点管理');
    expect(en.nodes.title).toBe('Node Management');
    for (const reason of [
      'certificate_authority_missing',
      'certificate_authority_unavailable',
      'certificate_private_key_unavailable',
      'configuration_disabled',
      'configuration_not_found',
      'environment_unavailable',
      'no_available_target',
      'template_invalid',
      'template_missing',
    ]) {
      expect(zh.configuration.readinessReasons[reason]).toBeTruthy();
      expect(en.configuration.readinessReasons[reason]).toBeTruthy();
    }
  });
});
