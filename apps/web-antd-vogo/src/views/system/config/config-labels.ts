import type { ConfigApi } from '#/api/system/config';

import { autoLockMinutesLabel } from '#/layouts/auto-lock';
import { $t, $te } from '#/locales';

/** 配置项在界面上的多语言名称；没有登记的配置显示服务端定义的名称。 */
const CONFIG_LABELS: Record<string, string> = {
  'site.adminEntryEnabled': 'system.texts.showAdminPortalEntry',
  'tenant.defaultHomePath': 'system.texts.defaultHomePath',
  'system.maintenance.enabled': 'system.texts.maintenanceMode',
  'system.maintenance.message': 'system.texts.maintenanceMessage',
  'platform.maintenance.enabled': 'system.texts.globalMaintenanceMode',
  'platform.maintenance.message': 'system.texts.globalMaintenanceMessage',
  'system.timezone': 'system.texts.systemTimezone',
  'system.requestMaxBodyMb': 'system.texts.requestMaxBodyMb',
  'brand.systemName': 'system.texts.systemName',
  'brand.logo': 'system.texts.brandLogo',
  'brand.logoDark': 'system.texts.brandLogoDark',
  'brand.favicon': 'system.texts.brandFavicon',
  'brand.primaryColor': 'system.texts.brandPrimaryColor',
  'brand.defaultAppearance': 'system.texts.brandDefaultAppearance',
  'brand.loginSlogan': 'system.texts.brandLoginSlogan',
  'brand.loginImage': 'system.texts.brandLoginImage',
  'footer.copyrightOwner': 'system.texts.footerCopyrightOwner',
  'footer.icp': 'system.texts.footerIcp',
  'footer.servicePhone': 'system.texts.footerServicePhone',
  'footer.serviceEmail': 'system.texts.footerServiceEmail',
  'legal.userAgreement': 'system.texts.legalUserAgreement',
  'legal.privacyPolicy': 'system.texts.legalPrivacyPolicy',
  'auth.accessTokenExpireMinutes': 'system.texts.accessTokenValidityInMinutes',
  'auth.singleSessionOnly': 'system.texts.keepOnlyOneSessionPerAccount',
  'auth.rememberAccountEnabled': 'system.texts.allowAccountRemembering',
  'security.login.maxFailedAttempts': 'system.texts.failedLoginLockThreshold',
  'security.login.lockMinutes': 'system.texts.accountLockDurationInMinutes',
  'security.password.forceChangeOnReset': 'system.texts.requirePasswordChangeAfterReset',
  'security.mfa.requireAdmin': 'system.texts.requireAdminMfa',
  'security.password.minLength': 'system.texts.minimumPasswordLength',
  'security.password.requireUppercase': 'system.texts.passwordMustContainAnUppercaseLetter',
  'security.password.requireLowercase': 'system.texts.passwordMustContainALowercaseLetter',
  'security.password.requireNumber': 'system.texts.passwordMustContainANumber',
  'security.password.requireSpecial': 'system.texts.passwordMustContainASpecialCharacter',
  'security.password.historyCount': 'system.texts.passwordHistoryCount',
  'security.password.maxAgeDays': 'system.texts.passwordMaxAgeDays',
  'security.login.adminIpAllowlist': 'system.texts.adminIpAllowlist',
  'security.login.captchaMode': 'system.texts.adminLoginCaptcha',
  'monitor.slowRequestThresholdMs': 'system.texts.slowRequestThresholdMilliseconds',
  'monitor.telemetryRetentionDays': 'system.texts.telemetryRetentionDays',
  'monitor.metricsEnabled': 'system.texts.metricsEnabled',
  'monitor.metricsAddress': 'system.texts.metricsAddress',
  'monitor.metricsToken': 'system.texts.metricsToken',
  'monitor.tracingEnabled': 'system.texts.tracingEnabled',
  'monitor.tracingEndpoint': 'system.texts.tracingEndpoint',
  'monitor.tracingSamplePercent': 'system.texts.tracingSamplePercent',
  'monitor.tracingServiceName': 'system.texts.tracingServiceName',
  'member.checkinPoints': 'system.texts.dailyCheckinPoints',
  'member.accessTokenExpireMinutes': 'system.texts.memberLoginValidityInMinutes',
  'member.deletedRetentionYears': 'system.texts.memberDeletedRetentionYears',
  'flow.enabled': 'system.texts.flowEnabled',
  'flow.maxActive': 'system.texts.flowMaxActive',
  'flow.defaultDueHours': 'system.texts.flowDefaultDueHours',
  'flow.reminderMinutes': 'system.texts.flowReminderMinutes',
  'flow.historyDays': 'system.texts.flowHistoryDays',
  'flow.timeoutEnabled': 'system.texts.flowTimeoutEnabled',
  'commerce.offlinePaymentInstruction': 'system.texts.offlinePaymentInstruction',
  'export.retentionDays': 'system.texts.exportRetentionDays',
  'export.backupStorageConfigId': 'system.texts.backupStorageLocation',
  'upload.maxSizeMb': 'system.texts.uploadSizeLimitMb',
  'upload.allowedExt': 'system.texts.allowedFileExtensions',
  'upload.signUrlExpireSeconds': 'system.texts.signedUrlValidityInSeconds',
  'upload.antivirus.enabled': 'system.texts.antivirusEnabled',
  'upload.antivirus.address': 'system.texts.antivirusAddress',
  'upload.antivirus.timeoutSeconds': 'system.texts.antivirusTimeoutSeconds',
  'upload.antivirus.maxSizeMb': 'system.texts.antivirusMaxSizeMb',
  'lockScreen.backgroundMode': 'system.texts.lockScreenBackgroundMode',
  'lockScreen.backgroundColor': 'system.texts.lockScreenBackgroundColor',
  'lockScreen.playMode': 'system.texts.lockScreenPlayMode',
  'lockScreen.imageId': 'system.texts.lockScreenImage',
  'lockScreen.intervalSeconds': 'system.texts.lockScreenIntervalSeconds',
  'lockScreen.allowUserOverride': 'system.texts.lockScreenAllowUserOverride',
  'lockScreen.autoLockMinutes': 'system.texts.lockScreenAutoLockMinutes',
  'sys.log.module': 'system.texts.operationLogModules',
  'audit.loginLog.retentionDays': 'system.texts.loginLogRetentionDays',
  'audit.operLog.retentionDays': 'system.texts.operationLogRetentionDays',
  'audit.cronLog.retentionDays': 'system.texts.scheduledTaskLogRetentionDays',
  'audit.memberLoginLog.retentionDays': 'system.texts.memberLoginLogRetentionDays',
  'audit.smsSendLog.retentionDays': 'system.texts.smsSendLogRetentionDays',
  'audit.queue.retentionDays': 'system.texts.completedQueueRetentionDays',
  'audit.configInstance.retentionDays': 'system.texts.offlineConfigInstanceRetentionDays',
  'audit.jobLog.retentionDays': 'system.texts.jobLogRetentionDays',
  'audit.jobExecution.retentionDays': 'system.texts.jobExecutionRetentionDays',
  'audit.jobAlert.retentionDays': 'system.texts.jobAlertRetentionDays',
};

const GROUP_TITLES: Record<string, string> = {
  audit: 'system.texts.auditConfiguration',
  auth: 'system.texts.loginAuthorization',
  basic: 'system.texts.basicConfiguration',
  brand: 'system.texts.brandConfiguration',
  commerce: 'system.texts.commerceConfiguration',
  flow: 'system.texts.flowConfiguration',
  footer: 'system.texts.footerConfiguration',
  legal: 'system.texts.legalConfiguration',
  lockScreen: 'system.texts.lockScreenConfiguration',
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

const OPTION_LABELS: Record<string, string> = {
  auto: 'system.texts.appearanceAuto',
  dark: 'system.texts.appearanceDark',
  light: 'system.texts.appearanceLight',
  theme: 'system.texts.lockScreenModeTheme',
  color: 'system.texts.lockScreenModeColor',
  gallery: 'system.texts.lockScreenModeGallery',
  fixed: 'system.texts.lockScreenPlayFixed',
  sequential: 'system.texts.lockScreenPlaySequential',
  random: 'system.texts.lockScreenPlayRandom',
  '10': 'system.texts.lockScreenInterval10',
  '30': 'system.texts.lockScreenInterval30',
  '60': 'system.texts.lockScreenInterval60',
  '300': 'system.texts.lockScreenInterval300',
};

/** 选项取值与其他配置项重复、含义不同的配置项（如分钟数），按配置项单独显示选项名称。 */
const LOGIN_CAPTCHA_MODE_LABELS: Record<string, string> = {
  always: 'system.texts.loginCaptchaAlways',
  failures: 'system.texts.loginCaptchaAfterFailures',
  off: 'system.texts.loginCaptchaOff',
};

const KEY_OPTION_LABELS: Record<string, (value: string) => string> = {
  'lockScreen.autoLockMinutes': (value) => autoLockMinutesLabel(Number(value)),
  // 操作日志模块是后台接口的路由分组；还没有登记名称的新分组直接显示路由名。
  'sys.log.module': (value) =>
    $te(`system.logModules.${value}`) ? $t(`system.logModules.${value}`) : value,
  'security.login.captchaMode': (value) => {
    const label = LOGIN_CAPTCHA_MODE_LABELS[value];
    return label ? $t(label) : value;
  },
};

export function configOptionLabel(key: string, value: string): string {
  const keyLabel = KEY_OPTION_LABELS[key];
  if (keyLabel) return keyLabel(value);
  const label = OPTION_LABELS[value];
  return label ? $t(label) : value;
}

type ConfigHintSource = Pick<
  ConfigApi.Setting,
  | 'defaultValue'
  | 'key'
  | 'kind'
  | 'limit'
  | 'locked'
  | 'max'
  | 'min'
  | 'options'
  | 'platformValue'
  | 'remark'
>;

/** 平台对租户取值的要求；平台没有约束时为空。 */
function platformRequirement(item: ConfigHintSource): string {
  if (item.limit === 'max') {
    return $t('system.texts.configPlatformMax', { value: item.platformValue });
  }
  if (item.limit === 'min') {
    return item.kind === 'boolean'
      ? $t('system.texts.configPlatformRequired')
      : $t('system.texts.configPlatformMin', { value: item.platformValue });
  }
  if (item.limit === 'subset') {
    return $t('system.texts.configPlatformExtensions', { value: item.platformValue });
  }
  return '';
}

/** 配置项说明：服务端定义的备注，加上默认值、数值的取值范围和平台的要求。 */
export function configHint(item: ConfigHintSource): string {
  if (item.locked) return $t('system.texts.configLockedByPackage');
  const parts: string[] = [];
  if (item.remark) parts.push(item.remark);
  // Markdown 的默认值是整篇协议模板，编辑框里就能看到；多选的默认值是一串取值，用「恢复默认」查看更直观。都不在说明里重复。
  if (item.defaultValue !== '' && item.kind !== 'markdown' && item.kind !== 'multi-select') {
    // 只有下拉配置的默认值换成选项名称；数字等直接显示，避免与同值的选项（如锁屏间隔「10 秒」）混淆。
    let value = item.defaultValue;
    if (item.kind === 'boolean') {
      value = $t(item.defaultValue === 'true' ? 'system.texts.yes' : 'system.texts.no');
    } else if (item.kind === 'select') {
      value = configOptionLabel(item.key, item.defaultValue);
    }
    parts.push($t('system.texts.configDefault', { value }));
  }
  if (item.kind === 'number' && item.max > item.min) {
    parts.push($t('system.texts.configRange', { min: item.min, max: item.max }));
  }
  const requirement = platformRequirement(item);
  if (requirement) parts.push(requirement);
  return parts.join('；');
}
