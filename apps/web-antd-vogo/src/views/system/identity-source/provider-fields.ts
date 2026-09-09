import type { IdentityConfig, IdentityKind } from '#/api/system/identity-source';

export const enterpriseKinds: IdentityKind[] = [
  'okta',
  'authing',
  'entra',
  'google_workspace',
  'keycloak',
  'moka',
  'beisen',
];
export const federationKinds: IdentityKind[] = ['oauth2', 'oidc', 'saml'];
export const loginOnly = (kind?: IdentityKind) => !!kind && federationKinds.includes(kind);
export const dataOnly = (kind?: IdentityKind) => kind === 'moka' || kind === 'beisen';
export interface ConnectionField {
  key: Exclude<keyof IdentityConfig, 'allowedGroups' | 'federation' | 'kind' | 'rootIds'>;
  label: string;
  placeholder?: string;
  multiline?: boolean;
  secret?: boolean;
}
export const providerFields: Partial<Record<IdentityKind, ConnectionField[]>> = {
  okta: [
    { key: 'issuerUrl', label: 'issuerUrl', placeholder: 'https://company.okta.com' },
    { key: 'appId', label: 'oidcClientId' },
    { key: 'directorySecret', label: 'oktaApiToken', secret: true },
  ],
  authing: [
    { key: 'issuerUrl', label: 'issuerUrl', placeholder: 'https://company.authing.cn/oidc' },
    { key: 'appId', label: 'oidcClientId' },
    { key: 'corpId', label: 'authingUserPool' },
    { key: 'directorySecret', label: 'authingPoolSecret', secret: true },
  ],
  entra: [
    { key: 'corpId', label: 'entraTenantId', placeholder: '00000000-0000-0000-0000-000000000000' },
    { key: 'appId', label: 'oidcClientId' },
  ],
  google_workspace: [
    { key: 'appId', label: 'oidcClientId' },
    { key: 'corpId', label: 'googleCustomerId', placeholder: 'C01234567' },
    { key: 'directoryUser', label: 'googleDelegate', placeholder: 'admin@example.com' },
    { key: 'directorySecret', label: 'googleServiceAccount', secret: true, multiline: true },
  ],
  keycloak: [
    { key: 'issuerUrl', label: 'issuerUrl', placeholder: 'https://sso.example.com/realms/company' },
    { key: 'appId', label: 'oidcClientId' },
    { key: 'directoryAppId', label: 'directoryClientId' },
    { key: 'directorySecret', label: 'directoryClientSecret', secret: true },
  ],
  moka: [
    { key: 'corpId', label: 'mokaEntCode' },
    { key: 'appId', label: 'mokaEmployeeApiCode' },
    { key: 'agentId', label: 'mokaDepartmentApiCode' },
    { key: 'directorySecret', label: 'mokaSigningKey', secret: true, multiline: true },
  ],
  beisen: [{ key: 'appId', label: 'beisenKey' }],
};
