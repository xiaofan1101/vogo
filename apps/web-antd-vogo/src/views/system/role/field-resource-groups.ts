import type { RoleApi } from '#/api/system/role';

// Presentation order from the approved resource navigator. Permission ownership
// and the returned catalog remain server-controlled; this does not grant access.
const resourceGroups = [
  [
    'system',
    [
      'system:dept',
      'system:menu',
      'system:post',
      'system:role',
      'system:user',
      'system:config',
      'system:app-config',
      'system:dict-data',
      'system:dict-type',
    ],
  ],
  [
    'member',
    [
      'member:tenant-member',
      'member:level',
      'member:login-log',
      'member:points-log',
      'member:group',
      'member:menu',
      'member:balance-log',
      'member:checkin',
      'member:notice',
    ],
  ],
  ['cms', ['cms:article', 'cms:doc', 'cms:block', 'cms:category', 'cms:doc-category', 'cms:page']],
  [
    'tenant',
    [
      'tenant',
      'tenant:backup',
      'tenant:contract',
      'tenant:invoice',
      'tenant:order',
      'tenant:package',
      'tenant:package-sync',
      'tenant:payment',
      'tenant:reconcile',
      'tenant:quota',
      'tenant:refund',
      'tenant:renew-record',
      'tenant:subscription',
    ],
  ],
  [
    'config-center',
    [
      'config-center:app',
      'config-center:environment',
      'config-center:cluster',
      'config-center:namespace',
      'config-center:link',
      'config-center:item',
      'config-center:release',
      'config-center:access',
      'config-center:instance',
    ],
  ],
  [
    'job-center',
    [
      'job-center:job',
      'job-center:execution',
      'job-center:shard',
      'job-center:attempt',
      'job-center:log',
      'job-center:alert',
      'job-center:alert-event',
    ],
  ],
  [
    'agent-manager',
    [
      'agent-manager:environment',
      'agent-manager:configuration',
      'agent-manager:enrollment',
      'agent-manager:node',
      'agent-manager:ca',
      'agent-manager:certificate',
      'agent-manager:diagnostic',
    ],
  ],
  [
    'notification-center',
    [
      'system:notice',
      'notification:template',
      'notification:channel',
      'notification:delivery',
      'sms:template',
      'sms:variable',
      'sms:log',
    ],
  ],
  [
    'monitor',
    [
      'monitor:server',
      'system:cron',
      'system:cron-log',
      'monitor:oper-log',
      'monitor:login-log',
      'monitor:request',
      'monitor:alert-rule',
      'monitor:alert-incident',
      'monitor:alert-delivery',
    ],
  ],
  ['tools', ['platform:audit', 'dev:gen', 'system:attachment', 'system:export-task']],
] as const;

export function groupFieldResources(resources: RoleApi.FieldPermissionResource[]) {
  const positions = new Map<string, { module: string; order: number }>();
  for (const [module, codes] of resourceGroups) {
    codes.forEach((code, order) => positions.set(code, { module, order }));
  }
  const moduleFor = (resource: RoleApi.FieldPermissionResource) =>
    positions.get(resource.code)?.module ||
    (resource.module === 'dev' || resource.module === 'platform' ? 'tools' : resource.module);
  const groups: { module: string; resources: RoleApi.FieldPermissionResource[] }[] = [];
  const grouped = new Set<string>();
  for (const [module] of resourceGroups) {
    const children = resources
      .filter((resource) => moduleFor(resource) === module)
      .toSorted(
        (a, b) =>
          (positions.get(a.code)?.order ?? Infinity) - (positions.get(b.code)?.order ?? Infinity),
      );
    if (!children.length) continue;
    children.forEach((resource) => grouped.add(resource.code));
    groups.push({ module, resources: children });
  }
  // Keep newly returned resources visible even before their display order is registered.
  const other = resources.filter((resource) => !grouped.has(resource.code));
  if (other.length) groups.push({ module: 'other', resources: other });
  return groups;
}
