import type { ConfigApi } from '#/api/system/config';

import { $t } from '#/locales';

// 页面只负责排列控件，服务端按分组权限决定能读写的配置键。
function groupKey(section: ConfigApi.Section, key: string) {
  if (section === 'ip-allowlist') return 'allowlist';
  if (section === 'ip-blocklist') return 'blocklist';
  if (section === 'login-policy') {
    if (key.startsWith('security.login.')) return 'protection';
    if (key.startsWith('security.password.')) return 'password';
    if (key.startsWith('security.mfa.')) return 'mfa';
    return 'sessions';
  }
  if (key.startsWith('security.headers.')) return 'browser';
  if (key.startsWith('security.identity.')) return 'identity';
  if (key.startsWith('security.outboundHttp.')) return 'outbound';
  return 'network';
}

export function securityGroups(section: ConfigApi.Section, source: ConfigApi.Setting[]) {
  const items = source.map((item) => ({ ...item, group: groupKey(section, item.key) }));
  const groups = [
    'protection',
    'password',
    'mfa',
    'sessions',
    'network',
    'browser',
    'identity',
    'outbound',
    'allowlist',
    'blocklist',
  ]
    .filter((key) => items.some((item) => item.group === key))
    .map((key) => ({ key, title: $t(`security.center.${key}`) }));
  return { groups, items };
}
