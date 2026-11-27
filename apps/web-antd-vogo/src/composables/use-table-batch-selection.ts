import { computed, ref } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';

type TableRowKey = number | string;
export type TableBatchAction = 'delete' | 'disable' | 'enable';

interface TableBatchSelectionOptions<RecordType, DeleteResult> {
  deleteRequest?: (ids: string[]) => Promise<DeleteResult>;
  getCheckboxProps?: (record: RecordType) => { disabled?: boolean };
  /** 批量删除后的结果提示，例如说明有多少条被保留；不提供时提示操作成功。 */
  notifyDeleteResult?: (result: DeleteResult) => void;
  onSuccess?: () => Promise<unknown> | unknown;
  statusRequest?: (ids: string[], enabled: boolean) => Promise<unknown>;
}

export function useTableBatchSelection<
  RecordType = Record<string, unknown>,
  DeleteResult = unknown,
>(options: TableBatchSelectionOptions<RecordType, DeleteResult> = {}) {
  const selectedRowKeys = ref<TableRowKey[]>([]);
  const selectedRows = ref<RecordType[]>([]);
  const loadingAction = ref<'' | TableBatchAction>('');

  const rowSelection = computed(() => ({
    getCheckboxProps: options.getCheckboxProps,
    onChange: (keys: TableRowKey[], rows: RecordType[]) => {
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

  async function completeBatchAction(notify?: () => void) {
    await options.onSuccess?.();
    if (notify) {
      notify();
      return;
    }
    message.success($t('operations.common.operationSuccess'));
  }

  async function handleBatchDelete() {
    const request = options.deleteRequest;
    if (!request) return;
    await runBatchAction('delete', async (ids) => {
      const result = await request(ids);
      const notify = options.notifyDeleteResult;
      await completeBatchAction(notify ? () => notify(result) : undefined);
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
