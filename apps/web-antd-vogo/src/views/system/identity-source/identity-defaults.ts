import type {
  IdentityFederation,
  IdentityKind,
  IdentitySource,
} from '#/api/system/identity-source';

/** 新建身份源时表单的初值：默认按 LDAP（Active Directory）填好常用属性。 */
export function newIdentitySource(): IdentitySource {
  return {
    id: '0',
    version: 0,
    name: '',
    kind: 'ldap',
    status: 2,
    autoCreate: false,
    syncInterval: 3600,
    staleSeconds: 600,
    maxRevokePercent: 20,
    mappings: [],
    config: {
      organization: { mode: 'independent', rootDeptId: '0', mappings: [] },
      rootIds: [],
      allowedGroups: [],
      flavor: 'ad',
      tlsMode: 'ldaps',
      idAttr: 'objectGUID',
      loginAttr: 'sAMAccountName',
      nameAttr: 'displayName',
      emailAttr: 'mail',
      phoneAttr: 'telephoneNumber',
      userFilter: '(&(objectClass=user)(sAMAccountName={username}))',
      redirectUrl: `${location.origin}${import.meta.env.BASE_URL}auth/identity-callback`,
    },
  };
}

/** 新建登录型身份源时用户标识字段的默认路径。 */
function defaultSubjectField(kind: IdentityKind) {
  if (kind === 'oidc') return '/sub';
  if (kind === 'oauth2') return '/id';
  return '';
}

/** 切换到登录型身份源（OIDC、OAuth 2.0、SAML）时的协议配置初值。 */
export function defaultFederation(kind: IdentityKind): IdentityFederation {
  return {
    authorizationUrl: '',
    tokenUrl: '',
    userInfoUrl: '',
    jwksUrl: '',
    tokenAuthMethod: 'client_secret_basic',
    scopes: kind === 'oidc' ? ['profile', 'email'] : [],
    fields: {
      subject: defaultSubjectField(kind),
      username: kind === 'oidc' ? '/preferred_username' : '',
      name: kind === 'saml' ? '' : '/name',
      email: kind === 'saml' ? '' : '/email',
      phone: '',
      groups: '',
      active: '',
      activeValue: '',
    },
    saml: {
      ssoUrl: '',
      acsUrl: `${location.origin}/api/v1/admin/auth/identity/saml/acs`,
      idpCert: '',
      certificate: '',
      nameIdFormat: 'persistent',
    },
  };
}

/** LDAP 两种目录（Active Directory、OpenLDAP）的默认属性和登录过滤条件。 */
export function ldapFlavorDefaults(flavor: string) {
  return flavor === 'ad'
    ? {
        idAttr: 'objectGUID',
        loginAttr: 'sAMAccountName',
        userFilter: '(&(objectClass=user)(sAMAccountName={username}))',
      }
    : {
        idAttr: 'entryUUID',
        loginAttr: 'uid',
        userFilter: '(&(objectClass=inetOrgPerson)(uid={username}))',
      };
}
