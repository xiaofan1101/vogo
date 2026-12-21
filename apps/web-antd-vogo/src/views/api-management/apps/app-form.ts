import type { APIApp, APIAppGrant, APIScopeNames } from '#/api/open-api';

/** 新建应用的授权默认值：每分钟额度默认等于上限 6000，每日配额 0 表示不限。 */
export function emptyGrant(): APIAppGrant {
  return {
    apiCodes: [],
    configAppId: '0',
    configEnvironmentId: '0',
    dailyQuota: 0,
    ipAllowlist: [],
    ipAllowlistRequired: false,
    jobId: '0',
    namespaceScopes: [],
    rateLimitPerMinute: 6000,
  };
}

/** 从应用记录取出授权和限制。 */
export function grantOf(app: APIApp): APIAppGrant {
  return {
    apiCodes: [...app.apiCodes],
    configAppId: app.configAppId,
    configEnvironmentId: app.configEnvironmentId,
    dailyQuota: app.dailyQuota,
    ipAllowlist: [...app.ipAllowlist],
    ipAllowlistRequired: app.ipAllowlistRequired,
    jobId: app.jobId,
    namespaceScopes: [...app.namespaceScopes],
    rateLimitPerMinute: app.rateLimitPerMinute,
  };
}

export function namesOf(app?: APIApp): APIScopeNames {
  return {
    configAppName: app?.configAppName,
    configEnvironmentName: app?.configEnvironmentName,
    jobName: app?.jobName,
  };
}
