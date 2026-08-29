import type { AgentManagerApi } from '#/api/agent-manager';

import { describe, expect, it } from 'vitest';

import {
  authMethods,
  kmsFields,
  secretProviders,
  validateSecretSettings,
} from '../agent-manager/configuration/secret-setting-options';

const cloudItem = (
  provider: Exclude<AgentManagerApi.SecretProvider, 'plaintext'>,
): AgentManagerApi.SecretSettingSaveParams => {
  const item: AgentManagerApi.SecretSettingSaveParams = {
    authConfigured: true,
    authMethod: authMethods[provider][0]?.value,
    ciphertext: 'Y2lwaGVydGV4dA==',
    configured: true,
    key: `${provider}.secret`,
    provider,
  };
  for (const field of kmsFields[provider]) {
    if (field.required) (item as unknown as Record<string, unknown>)[field.key] = 'configured';
  }
  if (provider === 'azure') item.vaultUrl = 'https://vault.vault.azure.net';
  if (provider === 'huawei') item.region = 'ap-southeast-3';
  return item;
};

describe('Agent sensitive setting editor contracts', () => {
  it('exposes only the tenant-safe explicit credential allowlist', () => {
    expect(secretProviders).toEqual([
      'plaintext',
      'aws',
      'gcp',
      'azure',
      'alibaba',
      'tencent',
      'huawei',
    ]);
    expect(
      Object.fromEntries(
        Object.entries(authMethods).map(([provider, methods]) => [
          provider,
          methods.map((method) => method.value),
        ]),
      ),
    ).toEqual({
      alibaba: ['access_key', 'sts', 'ram_role_arn'],
      aws: ['static'],
      azure: ['client_secret', 'client_certificate'],
      gcp: ['credentials_json'],
      huawei: ['static'],
      tencent: ['static', 'role_arn'],
    });
    for (const provider of secretProviders.filter(
      (value): value is Exclude<AgentManagerApi.SecretProvider, 'plaintext'> =>
        value !== 'plaintext',
    )) {
      expect(authMethods[provider].every((method) => method.credentialSource === 'explicit')).toBe(
        true,
      );
      expect(kmsFields[provider].some((field) => field.key === 'endpoint')).toBe(false);
      expect(validateSecretSettings([cloudItem(provider)])).toBeUndefined();
    }
  });

  it('rejects custom endpoints and non-official credential inputs before save', () => {
    expect(validateSecretSettings([{ ...cloudItem('aws'), endpoint: 'https://localhost' }])).toBe(
      'customEndpointNotAllowed',
    );
    expect(
      validateSecretSettings([
        { ...cloudItem('azure'), vaultUrl: 'https://attacker.example/vault' },
      ]),
    ).toBe('azureVaultUrlInvalid');
    expect(
      validateSecretSettings([
        {
          ...cloudItem('gcp'),
          authConfig: { credentialsJson: '{"type":"external_account"}' },
          authConfigured: false,
        },
      ]),
    ).toBe('gcpServiceAccountCredentialsInvalid');
    expect(validateSecretSettings([{ ...cloudItem('aws'), authMethod: 'profile' }])).toBe(
      'authMethodRequired',
    );
  });

  it('requires write-only values for new plaintext and explicit cloud credentials', () => {
    expect(
      validateSecretSettings([
        {
          authConfigured: false,
          configured: false,
          key: 'runtime.key',
          provider: 'plaintext',
        },
      ]),
    ).toBe('valueRequired');
    expect(
      validateSecretSettings([
        {
          ...cloudItem('aws'),
          authConfigured: false,
          authMethod: 'static',
          authConfig: { accessKeyId: 'id' },
        },
      ]),
    ).toBe('authFieldRequired');
  });

  it('rejects duplicate keys and collisions are checked before saving', () => {
    const first = cloudItem('gcp');
    expect(validateSecretSettings([first, { ...first }])).toBe('duplicateKey');
  });
});
