import type { Ref } from 'vue';

import { computed } from 'vue';

import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

const t = (key: string) => $t(`identity.${key}`);

export function identityField(key: string, width: number) {
  return { key, dataIndex: key, title: t(key), width };
}

function identityTime(key: string) {
  return { ...identityField(key, LIST_WIDTH.dateTime), customRender: renderDateTimeCell };
}

/** 身份源列表、账号页签和同步记录页签的表格列；人事数据源的账号页签列不同。 */
export function useIdentityColumns(isDataOnly: Ref<boolean>) {
  const columns = computed(() => [
    identityField('name', LIST_WIDTH.name),
    identityField('kind', 140),
    identityField('boundUsers', 130),
    identityTime('lastSyncAt'),
    identityField('lastError', 300),
    identityField('status', LIST_WIDTH.status),
    createActionColumn(2),
  ]);
  const accountColumns = computed(() => [
    identityField('username', LIST_WIDTH.username),
    identityField('displayName', LIST_WIDTH.personName),
    ...(isDataOnly.value
      ? [
          identityField('email', LIST_WIDTH.email),
          identityField('phone', LIST_WIDTH.phone),
          identityField('departmentIds', 240),
          identityTime('verifiedAt'),
          identityField('status', 130),
        ]
      : [
          identityField('externalId', 240),
          identityField('userId', LIST_WIDTH.id),
          identityField('reason', 260),
          identityField('status', 130),
          createActionColumn(2),
        ]),
  ]);
  const runColumns = computed(() => [
    identityField('mode', 120),
    { key: 'users', title: $t('listColumns.usersCount'), width: 135, align: 'right' as const },
    {
      key: 'departments',
      title: $t('listColumns.departmentsCount'),
      width: 135,
      align: 'right' as const,
    },
    { key: 'revoked', title: $t('listColumns.revokedCount'), width: 135, align: 'right' as const },
    identityField('errorMessage', 300),
    identityTime('finishedAt'),
    identityField('status', 130),
    identityTime('createdAt'),
    createActionColumn(1, 120),
  ]);
  return { accountColumns, columns, runColumns };
}
