import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';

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

  // 跨页操作必须逐条核对选中行。缺少行快照时保持按钮禁用。
  function allSelected(match: (row: RecordType) => boolean) {
    return (
      selectedIds.value.length > 0 &&
      selectedRows.value.length === selectedIds.value.length &&
      selectedRows.value.every((row) => row && match(row as RecordType))
    );
  }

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
    } catch (error) {
      if (!(error instanceof StepUpInterrupted)) throw error;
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
    allSelected,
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

/**
 * 只读列表的勾选只用于「导出本页已选」。currentKeys 返回当前页各行的行键；翻页、刷新或切换范围后
 * 只保留仍在当前页的勾选，左侧显示的已选数与导出条数一致。
 */
export function useTableExportSelection(currentKeys: () => readonly TableRowKey[]) {
  const { clearSelection, rowSelection, selectedRowKeys } = useTableBatchSelection();
  watch(currentKeys, (keys) => {
    const visible = new Set(keys.map(String));
    if (selectedRowKeys.value.every((key) => visible.has(String(key)))) return;
    selectedRowKeys.value = selectedRowKeys.value.filter((key) => visible.has(String(key)));
  });
  return reactive({
    clearSelection,
    rowSelection,
    selectedCount: computed(() => selectedRowKeys.value.length),
  });
}
export type TableExportSelection = ReturnType<typeof useTableExportSelection>;
