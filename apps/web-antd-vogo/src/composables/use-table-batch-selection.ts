import { computed, ref } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';

type TableRowKey = number | string;
export type TableBatchAction = 'custom' | 'delete' | 'disable' | 'enable';

interface TableBatchSelectionOptions<RecordType> {
  deleteRequest?: (ids: string[]) => Promise<unknown>;
  getCheckboxProps?: (record: RecordType) => { disabled?: boolean };
  onSuccess?: () => unknown;
  statusRequest?: (ids: string[], enabled: boolean) => Promise<unknown>;
}

export function useTableBatchSelection<RecordType = Record<string, unknown>>(
  options: TableBatchSelectionOptions<RecordType> = {},
) {
  const selectedRowKeys = ref<TableRowKey[]>([]);
  const selectedRows = ref<RecordType[]>([]);
  const loadingAction = ref<'' | TableBatchAction>('');

  const rowSelection = computed(() => ({
    // 保留跨页记录和行键，供批量确认、状态校验使用。查询范围变更由 useListQuery 清空。
    preserveSelectedRowKeys: true,
    getCheckboxProps: options.getCheckboxProps,
    onChange: (keys: TableRowKey[], rows: RecordType[]) => {
      if (loadingAction.value) return;
      selectedRowKeys.value = [...keys];
      selectedRows.value = [...rows];
    },
    selectedRowKeys: selectedRowKeys.value,
  }));

  const selectedIds = computed(() => selectedRowKeys.value.map(String));

  function clearSelection() {
    selectedRowKeys.value = [];
    selectedRows.value = [];
  }

  async function runBatchAction(
    action: TableBatchAction,
    request: (ids: string[]) => Promise<unknown>,
  ) {
    const ids = selectedIds.value;
    if (ids.length === 0 || loadingAction.value) return;
    loadingAction.value = action;
    try {
      await request(ids);
      clearSelection();
    } finally {
      loadingAction.value = '';
    }
  }

  async function completeBatchAction() {
    await options.onSuccess?.();
    message.success($t('operations.common.operationSuccess'));
  }

  function handleBatchAction(request: (ids: string[]) => Promise<unknown>) {
    return runBatchAction('custom', async (ids) => {
      await request(ids);
      await completeBatchAction();
    });
  }

  async function handleBatchDelete() {
    const request = options.deleteRequest;
    if (!request) return;
    await runBatchAction('delete', async (ids) => {
      await request(ids);
      await completeBatchAction();
    });
  }

  async function handleBatchStatus(enabled: boolean) {
    const request = options.statusRequest;
    if (!request) return;
    await runBatchAction(enabled ? 'enable' : 'disable', async (ids) => {
      await request(ids, enabled);
      await completeBatchAction();
    });
  }

  return {
    clearSelection,
    handleBatchAction,
    handleBatchDelete,
    handleBatchStatus,
    loadingAction,
    rowSelection,
    runBatchAction,
    selectedIds,
    selectedRowKeys,
    selectedRows,
  };
}
