import { $t } from '#/locales';

import { LIST_WIDTH } from './list-column-width';

export function createManualOrderColumn() {
  return {
    align: 'right' as const,
    dataIndex: 'sort',
    title: $t('operations.common.sort'),
    width: LIST_WIDTH.sort,
  };
}

export function createSiblingOrderColumn() {
  return {
    fixed: 'left' as const,
    key: 'siblingOrder',
    title: $t('operations.common.sort'),
    width: 116,
  };
}
