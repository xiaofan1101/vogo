import type { Ref } from 'vue';

import type { CommerceApi } from '#/api/platform/commerce';

import { computed, ref } from 'vue';

import { useAccess } from '@vben/access';

import {
  batchCloseCommerceOrdersApi,
  batchReviewCommerceContractsApi,
} from '#/api/platform/commerce';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';

type CommerceRow =
  | CommerceApi.Contract
  | CommerceApi.Invoice
  | CommerceApi.Order
  | CommerceApi.Payment
  | CommerceApi.Refund;

const maxBatchSize = 100;

export function hasContractAttachment(contract: CommerceRow) {
  return Boolean(
    ('attachmentId' in contract && contract.attachmentId && contract.attachmentId !== '0') ||
    ('attachmentUrl' in contract && contract.attachmentUrl?.trim()),
  );
}

// 合计只使用可见的整分金额。缺少金额、币种或租户时不允许确认，避免把隐藏值当作零。
function closeSummary(rows: CommerceRow[]) {
  const tenants = new Set<string>();
  const amounts = new Map<string, number>();
  for (const row of rows) {
    if (
      !('currency' in row) ||
      !row.currency ||
      !row.tenantId ||
      !Number.isSafeInteger(row.amountCents)
    )
      return undefined;
    tenants.add(row.tenantId);
    const sum = (amounts.get(row.currency) ?? 0) + row.amountCents;
    if (!Number.isSafeInteger(sum)) return undefined;
    amounts.set(row.currency, sum);
  }
  return {
    count: rows.length,
    tenants: tenants.size,
    amount: [...amounts]
      .map(([currency, cents]) => `${currency} ${(cents / 100).toFixed(2)}`)
      .join(' + '),
  };
}

export function useCommerceBatch(activeTab: Ref<string>, reload: () => Promise<void>) {
  const { hasAccessByCodes } = useAccess();
  const {
    clearSelection,
    handleBatchAction,
    loadingAction,
    rowSelection,
    runBatchAction,
    selectedIds,
    selectedRows,
  } = useTableBatchSelection<CommerceRow>({ onSuccess: reload });
  const closeResults = ref<(CommerceApi.BatchCloseItem & { orderNo: string })[]>([]);
  const closeResultOpen = ref(false);
  const resultTitle = computed(() => {
    const closed = closeResults.value.filter((item) => item.status === 3).length;
    const paid = closeResults.value.filter((item) => item.status === 2).length;
    return $t('tenant.commerce.batchCloseResult', {
      closed,
      paid,
      failed: closeResults.value.length - closed - paid,
    });
  });

  async function closeOrders() {
    const names = new Map(selectedRows.value.map((row) => [row.id, row.orderNo]));
    await runBatchAction('custom', async (ids) => {
      const { items } = await batchCloseCommerceOrdersApi(ids);
      closeResults.value = items.map((item) => ({
        ...item,
        orderNo: names.get(item.orderId) || item.orderId,
      }));
      closeResultOpen.value = true;
    });
    await reload();
  }

  const batch = computed(() => {
    const count = selectedIds.value.length;
    const rows = selectedRows.value;
    let hint = '';
    if (count > maxBatchSize) hint = $t('tenant.commerce.batchLimit');
    else if (rows.length !== count || rows.some((row) => !row))
      hint = $t('operations.common.unavailable');

    if (activeTab.value === 'orders' && hasAccessByCodes(['tenant:commerce:batch-close'])) {
      if (!hint && rows.some((row) => row.status !== 1))
        hint = $t('tenant.commerce.batchPendingOnly');
      const summary = hint ? undefined : closeSummary(rows);
      if (!hint && !summary) hint = $t('operations.common.unavailable');
      return {
        hint,
        actions: [
          {
            key: 'close',
            danger: true,
            label: $t('tenant.commerce.batchClose'),
            disabled: !!hint,
            confirm: summary
              ? [
                  $t('tenant.commerce.batchCloseConfirm', summary),
                  $t('tenant.commerce.batchCloseRisk'),
                ].join(' ')
              : '',
            run: closeOrders,
          },
        ],
      };
    }
    if (activeTab.value === 'contracts' && hasAccessByCodes(['tenant:commerce:contract'])) {
      if (
        !hint &&
        rows.some(
          (row) =>
            (row.status !== 'draft' && row.status !== 'rejected') || !hasContractAttachment(row),
        )
      )
        hint = $t('tenant.commerce.batchReviewEligible');
      return {
        hint,
        actions: [
          {
            key: 'review',
            label: $t('tenant.commerce.batchReview'),
            disabled: !!hint,
            confirm: $t('tenant.commerce.batchReviewConfirm', { count }),
            run: () => handleBatchAction(batchReviewCommerceContractsApi),
          },
        ],
      };
    }
    return { hint: '', actions: [] };
  });

  return {
    batch,
    clearSelection,
    closeResultOpen,
    closeResults,
    loadingAction,
    resultTitle,
    rowSelection,
    selectedIds,
  };
}
