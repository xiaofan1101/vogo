import type { AgentManagerApi } from '#/api/agent-manager';

export type SecretFieldKind = 'number' | 'password' | 'text' | 'textarea';

export interface SecretFieldDefinition {
  key: string;
  kind?: SecretFieldKind;
  required?: boolean;
}

export interface AuthMethodDefinition {
  credentialSource: 'explicit';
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
  alibaba: [{ key: 'region', required: true }],
  aws: [{ key: 'region', required: true }, { key: 'keyId' }, { key: 'algorithm' }],
  azure: [
    { key: 'vaultUrl', required: true },
    { key: 'keyId', required: true },
    { key: 'keyVersion' },
    { key: 'algorithm' },
  ],
  gcp: [{ key: 'keyId', required: true }],
  huawei: [{ key: 'region', required: true }, { key: 'keyId' }, { key: 'algorithm' }],
  tencent: [{ key: 'region', required: true }],
};

function explicit(value: string, fields: SecretFieldDefinition[] = []): AuthMethodDefinition {
  return { credentialSource: 'explicit', fields, value };
}

export const authMethods: Record<
  Exclude<AgentManagerApi.SecretProvider, 'plaintext'>,
  AuthMethodDefinition[]
> = {
  alibaba: [
    explicit('access_key', [
      { key: 'accessKeyId', required: true },
      { key: 'accessKeySecret', kind: 'password', required: true },
    ]),
    explicit('sts', [
      { key: 'accessKeyId', required: true },
      { key: 'accessKeySecret', kind: 'password', required: true },
      { key: 'securityToken', kind: 'password', required: true },
    ]),
    explicit('ram_role_arn', [
      { key: 'accessKeyId', required: true },
      { key: 'accessKeySecret', kind: 'password', required: true },
      { key: 'roleArn', required: true },
      { key: 'roleSessionName' },
      { key: 'externalId', kind: 'password' },
      { key: 'durationSeconds', kind: 'number' },
    ]),
  ],
  aws: [
    explicit('static', [
      { key: 'accessKeyId', required: true },
      { key: 'secretAccessKey', kind: 'password', required: true },
      { key: 'sessionToken', kind: 'password' },
    ]),
  ],
  azure: [
    explicit('client_secret', [
      { key: 'tenantId', required: true },
      { key: 'clientId', required: true },
      { key: 'clientSecret', kind: 'password', required: true },
    ]),
    explicit('client_certificate', [
      { key: 'tenantId', required: true },
      { key: 'clientId', required: true },
      { key: 'certificatePem', kind: 'textarea', required: true },
      { key: 'certificatePassword', kind: 'password' },
    ]),
  ],
  gcp: [
    explicit('credentials_json', [{ key: 'credentialsJson', kind: 'textarea', required: true }]),
  ],
  huawei: [
    explicit('static', [
      { key: 'accessKey', required: true },
      { key: 'secretKey', kind: 'password', required: true },
      { key: 'securityToken', kind: 'password' },
      { key: 'projectId' },
    ]),
  ],
  tencent: [
    explicit('static', [
      { key: 'secretId', required: true },
      { key: 'secretKey', kind: 'password', required: true },
      { key: 'token', kind: 'password' },
    ]),
    explicit('role_arn', [
      { key: 'secretId', required: true },
      { key: 'secretKey', kind: 'password', required: true },
      { key: 'roleArn', required: true },
      { key: 'roleSessionName' },
      { key: 'durationSeconds', kind: 'number' },
    ]),
  ],
};

export function isOfficialAzureVaultUrl(value?: string) {
  try {
    const parsed = new URL((value ?? '').trim());
    if (
      parsed.protocol !== 'https:' ||
      parsed.username ||
      parsed.password ||
      parsed.port ||
      (parsed.pathname !== '' && parsed.pathname !== '/') ||
      parsed.search ||
      parsed.hash
    ) {
      return false;
    }
    const host = parsed.hostname.toLowerCase();
    const suffix = [
      '.vault.azure.net',
      '.vault.azure.cn',
      '.vault.usgovcloudapi.net',
      '.vault.microsoftazure.de',
    ].find((item) => host.endsWith(item));
    if (!suffix) return false;
    const name = host.slice(0, -suffix.length);
    return /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(name);
  } catch {
    return false;
  }
}

export function isGcpServiceAccountCredentials(value?: string) {
  try {
    const credentials = JSON.parse((value ?? '').trim()) as Record<string, unknown>;
    return (
      credentials.type === 'service_account' &&
      typeof credentials.client_email === 'string' &&
      Boolean(credentials.client_email.trim()) &&
      typeof credentials.private_key === 'string' &&
      Boolean(credentials.private_key.trim()) &&
      credentials.token_uri === 'https://oauth2.googleapis.com/token'
    );
  } catch {
    return false;
  }
}

export function authDefinition(provider: AgentManagerApi.SecretProvider, method?: string) {
  if (provider === 'plaintext') return undefined;
  return authMethods[provider].find((item) => item.value === method);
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
    if (item.endpoint?.trim()) return 'customEndpointNotAllowed';
    if (!item.ciphertext) return 'ciphertextRequired';
    const requiredKmsField = kmsFields[item.provider].find((field) => {
      const value = item[field.key as keyof typeof item];
      return field.required && !(typeof value === 'string' && value.trim());
    });
    if (requiredKmsField) return 'kmsFieldRequired';
    if (item.provider === 'azure' && !isOfficialAzureVaultUrl(item.vaultUrl)) {
      return 'azureVaultUrlInvalid';
    }
    const definition = authDefinition(item.provider, item.authMethod);
    if (!definition) return 'authMethodRequired';
    if (!item.authConfigured) {
      const missing = definition.fields.find(
        (field) => field.required && !item.authConfig?.[field.key]?.trim(),
      );
      if (missing) return 'authFieldRequired';
      if (
        item.provider === 'gcp' &&
        !isGcpServiceAccountCredentials(item.authConfig?.credentialsJson)
      ) {
        return 'gcpServiceAccountCredentialsInvalid';
      }
    }
  }
  return undefined;
}
