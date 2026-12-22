import type { ConfigApi } from '#/api/system/config';

import { $t } from '#/locales';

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

/** 配置项说明：服务端按界面语言翻译好的说明，加上默认值、数值的取值范围和平台的要求，用当前语言的分隔符连起来。 */
export function configHint(item: ConfigHintSource): string {
  if (item.locked && item.key === 'upload.antivirus.enabled') {
    return item.remark;
  }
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
      value = item.options.find((option) => option.value === item.defaultValue)?.label ?? value;
    }
    parts.push($t('system.texts.configDefault', { value }));
  }
  if (item.kind === 'number' && item.max > item.min) {
    parts.push($t('system.texts.configRange', { min: item.min, max: item.max }));
  }
  const requirement = platformRequirement(item);
  if (requirement) parts.push(requirement);
  return parts.join($t('system.texts.configHintSeparator'));
}
