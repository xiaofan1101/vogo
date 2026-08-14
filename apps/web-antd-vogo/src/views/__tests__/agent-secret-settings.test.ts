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
    authMethod: 'default',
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
  it('covers every cloud provider with an explicit default authentication selection', () => {
    expect(secretProviders).toEqual([
      'plaintext',
      'aws',
      'gcp',
      'azure',
      'alibaba',
      'tencent',
      'huawei',
    ]);
    for (const provider of secretProviders.filter(
      (value): value is Exclude<AgentManagerApi.SecretProvider, 'plaintext'> =>
        value !== 'plaintext',
    )) {
      expect(authMethods[provider].some((method) => method.value === 'default')).toBe(true);
      expect(validateSecretSettings([cloudItem(provider)])).toBeUndefined();
    }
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
