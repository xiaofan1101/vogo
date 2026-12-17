import { $t } from '#/locales';

// 文章和文档共用发布规则，各自传入权限结果、跨页勾选校验和状态接口。
export function publicationActions(
  canPublish: boolean,
  allSelected: (match: (record: { status: number }) => boolean) => boolean,
  changeStatus: (status: 1 | 2) => Promise<void>,
) {
  if (!canPublish) return [];
  return [
    {
      key: 'publish',
      label: $t('operations.common.batchPublish'),
      disabled: !allSelected((row) => row.status === 0 || row.status === 2),
      run: () => changeStatus(1),
    },
    {
      key: 'offline',
      label: $t('operations.common.batchOffline'),
      danger: true,
      disabled: !allSelected((row) => row.status === 1),
      run: () => changeStatus(2),
    },
  ];
}
