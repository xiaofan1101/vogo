import type { AuditInfo } from '#/api/core/audit';

import { $t } from '#/locales';

import { renderDateTimeCell } from './date-time-cell';
import { LIST_WIDTH } from './list-column-width';

export function formatAuditActor(id: string, name: string): string {
  if (name) return name;
  if (!id || id === '0') return $t('operations.common.systemUser');
  return `#${id}`;
}

export function createAuditColumns() {
  return [
    {
      customRender: ({ record }: { record: AuditInfo }) =>
        formatAuditActor(record.createdBy, record.createdByName),
      dataIndex: 'createdByName',
      title: $t('operations.common.createdBy'),
      width: LIST_WIDTH.actor,
    },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'createdAt',
      title: $t('operations.common.createdAt'),
      width: LIST_WIDTH.dateTime,
    },
    {
      customRender: ({ record }: { record: AuditInfo }) =>
        formatAuditActor(record.updatedBy, record.updatedByName),
      dataIndex: 'updatedByName',
      title: $t('operations.common.updatedBy'),
      width: LIST_WIDTH.actor,
    },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'updatedAt',
      title: $t('operations.common.updatedAt'),
      width: LIST_WIDTH.dateTime,
    },
  ];
}
