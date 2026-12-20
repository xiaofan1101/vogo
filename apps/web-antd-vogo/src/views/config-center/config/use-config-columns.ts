import { computed } from 'vue';

import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { LIST_WIDTH } from '#/utils/list-column-width';

/** 应用列表和配置项列表的表格列。 */
export function useConfigColumns() {
  const appColumns = computed(() => [
    {
      dataIndex: 'name',
      ellipsis: true,
      title: $t('config-center.config.applicationName'),
      width: LIST_WIDTH.name,
    },
    {
      dataIndex: 'appId',
      ellipsis: true,
      title: $t('config-center.config.applicationCode'),
      width: 210,
    },
    {
      dataIndex: 'owner',
      ellipsis: true,
      title: $t('config-center.config.owner'),
      width: LIST_WIDTH.actor,
    },
    {
      dataIndex: 'description',
      ellipsis: true,
      title: $t('config-center.common.description'),
      width: 280,
    },
    { dataIndex: 'status', title: $t('config-center.common.status'), width: LIST_WIDTH.status },
    ...createAuditColumns(),
    createActionColumn(3, 200),
  ]);
  const itemColumns = computed(() => [
    { dataIndex: 'key', ellipsis: true, title: $t('config-center.config.configKey'), width: 250 },
    {
      dataIndex: 'value',
      ellipsis: true,
      title: $t('config-center.config.configValue'),
      width: 320,
    },
    { dataIndex: 'valueType', title: $t('config-center.common.type'), width: 100 },
    { dataIndex: 'changeType', title: $t('config-center.common.change'), width: 90 },
    { dataIndex: 'status', title: $t('config-center.common.status'), width: LIST_WIDTH.status },
    ...createAuditColumns(),
    createActionColumn(1),
  ]);

  return { appColumns, itemColumns };
}
