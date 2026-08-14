import type { AgentManagerApi } from '#/api/agent-manager';

export type SecretFieldKind = 'number' | 'password' | 'text' | 'textarea';

export interface SecretFieldDefinition {
  key: string;
  kind?: SecretFieldKind;
  required?: boolean;
}

export interface AuthMethodDefinition {
  fields: SecretFieldDefinition[];
  value: string;
}

export const secretProviders: AgentManagerApi.SecretProvider[] = [
  'plaintext',
  'aws',
  'gcp',
  'azure',
  'alibaba',
  'tencent',
  'huawei',
];

export const kmsFields: Record<
  Exclude<AgentManagerApi.SecretProvider, 'plaintext'>,
  SecretFieldDefinition[]
> = {
  alibaba: [{ key: 'region', required: true }, { key: 'endpoint' }],
  aws: [
    { key: 'region', required: true },
    { key: 'keyId' },
    { key: 'endpoint' },
    { key: 'algorithm' },
  ],
  azure: [
    { key: 'vaultUrl', required: true },
    { key: 'keyId', required: true },
    { key: 'keyVersion' },
    { key: 'algorithm' },
  ],
  gcp: [{ key: 'keyId', required: true }, { key: 'endpoint' }],
  huawei: [{ key: 'region' }, { key: 'endpoint' }, { key: 'keyId' }, { key: 'algorithm' }],
  tencent: [{ key: 'region', required: true }, { key: 'endpoint' }],
};

export const authMethods: Record<
  Exclude<AgentManagerApi.SecretProvider, 'plaintext'>,
  AuthMethodDefinition[]
> = {
  alibaba: [
    { fields: [], value: 'default' },
    {
      fields: [
        { key: 'accessKeyId', required: true },
        { key: 'accessKeySecret', kind: 'password', required: true },
      ],
      value: 'access_key',
    },
    {
      fields: [
        { key: 'accessKeyId', required: true },
        { key: 'accessKeySecret', kind: 'password', required: true },
        { key: 'securityToken', kind: 'password', required: true },
      ],
      value: 'sts',
    },
    {
      fields: [
        { key: 'accessKeyId', required: true },
        { key: 'accessKeySecret', kind: 'password', required: true },
        { key: 'roleArn', required: true },
        { key: 'roleSessionName' },
        { key: 'externalId', kind: 'password' },
        { key: 'durationSeconds', kind: 'number' },
        { key: 'stsEndpoint' },
      ],
      value: 'ram_role_arn',
    },
    {
      fields: [
        { key: 'roleArn', required: true },
        { key: 'oidcProviderArn', required: true },
        { key: 'oidcTokenFilePath', required: true },
        { key: 'roleSessionName' },
        { key: 'durationSeconds', kind: 'number' },
        { key: 'stsEndpoint' },
      ],
      value: 'oidc_role_arn',
    },
    { fields: [{ key: 'roleName' }], value: 'ecs_ram_role' },
    {
      fields: [{ key: 'credentialsUri', required: true }],
      value: 'credentials_uri',
    },
  ],
  aws: [
    { fields: [], value: 'default' },
    {
      fields: [
        { key: 'accessKeyId', required: true },
        { key: 'secretAccessKey', kind: 'password', required: true },
        { key: 'sessionToken', kind: 'password' },
      ],
      value: 'static',
    },
    { fields: [{ key: 'profile', required: true }], value: 'profile' },
    {
      fields: [
        { key: 'roleArn', required: true },
        { key: 'tokenFilePath', required: true },
        { key: 'roleSessionName' },
      ],
      value: 'web_identity',
    },
    {
      fields: [
        { key: 'roleArn', required: true },
        { key: 'roleSessionName' },
        { key: 'externalId', kind: 'password' },
      ],
      value: 'assume_role',
    },
  ],
  azure: [
    { fields: [], value: 'default' },
    {
      fields: [
        { key: 'tenantId', required: true },
        { key: 'clientId', required: true },
        { key: 'clientSecret', kind: 'password', required: true },
      ],
      value: 'client_secret',
    },
    {
      fields: [
        { key: 'tenantId', required: true },
        { key: 'clientId', required: true },
        { key: 'certificatePem', kind: 'textarea', required: true },
        { key: 'certificatePassword', kind: 'password' },
      ],
      value: 'client_certificate',
    },
    {
      fields: [
        { key: 'tenantId', required: true },
        { key: 'clientId', required: true },
        { key: 'tokenFilePath', required: true },
      ],
      value: 'workload_identity',
    },
    { fields: [{ key: 'clientId' }], value: 'managed_identity' },
    { fields: [{ key: 'tenantId' }], value: 'azure_cli' },
    { fields: [{ key: 'tenantId' }], value: 'azure_developer_cli' },
    { fields: [{ key: 'tenantId' }], value: 'azure_powershell' },
  ],
  gcp: [
    { fields: [], value: 'default' },
    {
      fields: [{ key: 'credentialsJson', kind: 'textarea', required: true }],
      value: 'credentials_json',
    },
  ],
  huawei: [
    { fields: [], value: 'default' },
    {
      fields: [
        { key: 'accessKey', required: true },
        { key: 'secretKey', kind: 'password', required: true },
        { key: 'securityToken', kind: 'password' },
        { key: 'projectId' },
      ],
      value: 'static',
    },
    { fields: [], value: 'profile' },
    { fields: [], value: 'metadata' },
    { fields: [], value: 'pod_identity' },
  ],
  tencent: [
    { fields: [], value: 'default' },
    {
      fields: [
        { key: 'secretId', required: true },
        { key: 'secretKey', kind: 'password', required: true },
        { key: 'token', kind: 'password' },
      ],
      value: 'static',
    },
    { fields: [], value: 'profile' },
    { fields: [{ key: 'roleName' }], value: 'cvm_role' },
    {
      fields: [
        { key: 'secretId', required: true },
        { key: 'secretKey', kind: 'password', required: true },
        { key: 'roleArn', required: true },
        { key: 'roleSessionName' },
        { key: 'durationSeconds', kind: 'number' },
        { key: 'stsEndpoint' },
      ],
      value: 'role_arn',
    },
    {
      fields: [
        { key: 'providerId', required: true },
        { key: 'webIdentityToken', kind: 'password', required: true },
        { key: 'roleArn', required: true },
        { key: 'roleSessionName' },
        { key: 'durationSeconds', kind: 'number' },
        { key: 'stsEndpoint' },
      ],
      value: 'oidc_role_arn',
    },
  ],
};

export function authDefinition(provider: AgentManagerApi.SecretProvider, method?: string) {
  if (provider === 'plaintext') return undefined;
  return authMethods[provider].find((item) => item.value === (method || 'default'));
}

export function validateSecretSettings(
  items: AgentManagerApi.SecretSettingSaveParams[],
): string | undefined {
  const keys = new Set<string>();
  for (const item of items) {
    if (!/^[A-Za-z][A-Za-z0-9_.-]{0,127}$/.test(item.key)) return 'invalidKey';
    if (keys.has(item.key)) return 'duplicateKey';
    keys.add(item.key);
    if (item.provider === 'plaintext') {
      if (!item.configured && !item.value) return 'valueRequired';
      continue;
    }
    if (!item.ciphertext) return 'ciphertextRequired';
    const requiredKmsField = kmsFields[item.provider].find(
      (field) => field.required && !String(item[field.key as keyof typeof item] ?? '').trim(),
    );
    if (requiredKmsField) return 'kmsFieldRequired';
    if (item.provider === 'huawei' && !item.region && !item.endpoint) return 'kmsFieldRequired';
    const definition = authDefinition(item.provider, item.authMethod);
    if (!definition) return 'authMethodRequired';
    if (!item.authConfigured) {
      const missing = definition.fields.find(
        (field) => field.required && !item.authConfig?.[field.key]?.trim(),
      );
      if (missing) return 'authFieldRequired';
    }
  }
  return undefined;
}
