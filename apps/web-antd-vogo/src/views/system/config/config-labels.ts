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
  'upload.maxSizeMb': 'system.texts.uploadSizeLimitMb',
  'upload.allowedExt': 'system.texts.allowedFileExtensions',
  'upload.signUrlExpireSeconds': 'system.texts.signedUrlValidityInSeconds',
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
  security: 'system.texts.securityPolicy',
  upload: 'system.texts.uploadConfiguration',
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
  return value;
}
