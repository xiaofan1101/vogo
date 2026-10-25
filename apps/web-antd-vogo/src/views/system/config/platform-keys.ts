/** 与服务端 IsPlatformConfigKey 一致：这些配置影响整个平台，只能由平台租户维护。 */
const PLATFORM_CONFIG_KEYS = new Set([
  'sys.log.module',
  'system.timezone',
  'upload.driver',
  'upload.localPath',
]);
const PLATFORM_CONFIG_KEY_PREFIXES = ['upload.s3.', 'upload.minio.', 'upload.oss.'];

export function isPlatformConfigKey(key: string): boolean {
  return (
    PLATFORM_CONFIG_KEYS.has(key) ||
    PLATFORM_CONFIG_KEY_PREFIXES.some((prefix) => key.startsWith(prefix))
  );
}

interface KeyedGroup<F extends { key: string }> {
  fields: F[];
}

/** 租户只看到自己能维护的配置项，没有可见项的分组整体隐藏。 */
export function visibleConfigGroups<F extends { key: string }, G extends KeyedGroup<F>>(
  groups: G[],
  isPlatformTenant: boolean,
): G[] {
  if (isPlatformTenant) return groups;
  return groups
    .map((group) => ({
      ...group,
      fields: group.fields.filter((field) => !isPlatformConfigKey(field.key)),
    }))
    .filter((group) => group.fields.length > 0);
}
