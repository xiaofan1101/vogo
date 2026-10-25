import { $t } from '#/locales';

/** 配置项在界面上的多语言名称；没有登记的配置显示服务端定义的名称。 */
const CONFIG_LABELS: Record<string, string> = {
  'site.name': 'system.texts.platformName',
  'site.adminEntryEnabled': 'system.texts.showAdminPortalEntry',
  'tenant.defaultHomePath': 'system.texts.defaultHomePath',
  'system.maintenance.enabled': 'system.texts.maintenanceMode',
  'system.maintenance.message': 'system.texts.maintenanceMessage',
  'system.timezone': 'system.texts.systemTimezone',
  'auth.accessTokenExpireMinutes': 'system.texts.accessTokenValidityInMinutes',
  'auth.refreshTokenExpireDays': 'system.texts.refreshTokenValidityInDays',
  'auth.singleSessionOnly': 'system.texts.keepOnlyOneSessionPerAccount',
  'auth.rememberAccountEnabled': 'system.texts.allowAccountRemembering',
  'security.login.maxFailedAttempts': 'system.texts.failedLoginLockThreshold',
  'security.login.lockMinutes': 'system.texts.accountLockDurationInMinutes',
  'security.password.forceChangeOnReset': 'system.texts.requirePasswordChangeAfterReset',
  'security.password.minLength': 'system.texts.minimumPasswordLength',
  'security.password.requireUppercase': 'system.texts.passwordMustContainAnUppercaseLetter',
  'security.password.requireLowercase': 'system.texts.passwordMustContainALowercaseLetter',
  'security.password.requireNumber': 'system.texts.passwordMustContainANumber',
  'security.password.requireSpecial': 'system.texts.passwordMustContainASpecialCharacter',
  'monitor.slowRequestThresholdMs': 'system.texts.slowRequestThresholdMilliseconds',
  'monitor.telemetryRetentionDays': 'system.texts.telemetryRetentionDays',
  'member.checkinPoints': 'system.texts.dailyCheckinPoints',
  'export.retentionDays': 'system.texts.exportRetentionDays',
  'upload.driver': 'system.texts.defaultStorageDriver',
  'upload.maxSizeMb': 'system.texts.uploadSizeLimitMb',
  'upload.allowedExt': 'system.texts.allowedFileExtensions',
  'upload.signUrlExpireSeconds': 'system.texts.signedUrlValidityInSeconds',
  'upload.localPath': 'system.texts.localStorageDirectory',
  'upload.s3.endpoint': 'system.texts.s3Endpoint',
  'upload.s3.bucket': 'system.texts.s3Bucket',
  'upload.s3.region': 'system.texts.s3Region',
  'upload.s3.publicBaseUrl': 'system.texts.s3PublicAccessDomain',
  'upload.oss.endpoint': 'system.texts.ossEndpoint',
  'upload.oss.bucket': 'system.texts.ossBucket',
  'upload.oss.publicBaseUrl': 'system.texts.ossPublicAccessDomain',
  'sys.log.module': 'system.texts.operationLogModules',
  'audit.loginLog.retentionDays': 'system.texts.loginLogRetentionDays',
  'audit.operLog.retentionDays': 'system.texts.operationLogRetentionDays',
  'audit.cronLog.retentionDays': 'system.texts.scheduledTaskLogRetentionDays',
  'audit.memberLoginLog.retentionDays': 'system.texts.memberLoginLogRetentionDays',
  'audit.smsSendLog.retentionDays': 'system.texts.smsSendLogRetentionDays',
  'audit.queue.retentionDays': 'system.texts.completedQueueRetentionDays',
  'audit.configInstance.retentionDays': 'system.texts.offlineConfigInstanceRetentionDays',
  'audit.packageSync.retentionDays': 'system.texts.packageSyncHistoryRetentionDays',
};

const GROUP_TITLES: Record<string, string> = {
  audit: 'system.texts.auditConfiguration',
  auth: 'system.texts.loginAuthorization',
  basic: 'system.texts.basicConfiguration',
  export: 'system.texts.exportConfiguration',
  member: 'system.texts.memberConfiguration',
  monitor: 'system.texts.monitoringConfiguration',
  'object-storage': 'system.texts.objectStorage',
  security: 'system.texts.securityPolicy',
  upload: 'system.texts.uploadConfiguration',
};

const OPTION_LABELS: Record<string, string> = {
  local: 'system.texts.localStorage',
};

export function configLabel(key: string, name: string): string {
  const label = CONFIG_LABELS[key];
  return label ? $t(label) : name;
}

export function configGroupTitle(group: string): string {
  const title = GROUP_TITLES[group];
  return title ? $t(title) : group;
}

export function configOptionLabel(value: string): string {
  const label = OPTION_LABELS[value];
  return label ? $t(label) : value.toUpperCase();
}
