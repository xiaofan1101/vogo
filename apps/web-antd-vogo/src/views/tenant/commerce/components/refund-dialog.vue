<script lang="ts" setup>
import type { RefundTarget } from '../commerce-options';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createCommerceRefundApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'CommerceRefundDialog' });

const props = defineProps<{ target?: RefundTarget }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { modalProps, submit, submitting } = useModalSubmit(
  open,
  handleRefund,
  () => props.target?.orderId,
);

const refundOffline = ref(false);
const refundForm = ref({
  amountCents: undefined as number | undefined,
  orderId: '',
  reason: '',
  requestId: '',
});

function newRequestId() {
  return globalThis.crypto.randomUUID().replaceAll('-', '');
}

// 收起后请求可能失败，重试要沿用提交时的金额和请求号。订单发起和指定退款记录分别保存。
const collapsedRefunds = new Map<string, typeof refundForm.value>();
const draftKey = computed(() =>
  props.target?.requestId ? `refund:${props.target.requestId}` : `order:${props.target?.orderId}`,
);

function onCancel() {
  if (submitting.value) collapsedRefunds.set(draftKey.value, { ...refundForm.value });
}

watch(open, (value) => {
  const target = props.target;
  if (!value || !target) return;
  refundOffline.value = target.offline;
  refundForm.value = collapsedRefunds.get(draftKey.value) ?? {
    amountCents: target.amountCents,
    orderId: target.orderId,
    reason: target.reason,
    requestId: target.requestId ?? newRequestId(),
  };
  collapsedRefunds.delete(draftKey.value);
});

async function handleRefund(close: () => void) {
  const submitted = refundForm.value;
  const { amountCents, requestId } = submitted;
  if (!requestId) return;
  if (amountCents === undefined || amountCents <= 0) {
    message.warning($t('tenant.commerce.validateRefundAmount'));
    return;
  }
  const offline = refundOffline.value;
  const result = await createCommerceRefundApi({ ...submitted, amountCents });
  // 同一请求既可能从订单发起，也可能从退款记录重试。
  for (const [key, draft] of collapsedRefunds) {
    if (draft.requestId === requestId) collapsedRefunds.delete(key);
  }
  const current = refundForm.value;
  if (open.value && current !== submitted && current.requestId === requestId) {
    // 收起后重开了同一笔退款。已受理的请求不能再提交，新退款必须重新填金额。
    if (props.target?.requestId) {
      current.requestId = '';
    } else {
      current.requestId = newRequestId();
      current.amountCents = undefined;
      current.reason = '';
    }
  }
  if (result.status === 'success') {
    message.success(
      offline ? $t('tenant.commerce.offlineRefundRecorded') : $t('tenant.commerce.refundSucceeded'),
    );
  } else {
    message.info($t(`tenant.commerce.refundResult.${result.status}`));
  }
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :ok-button-props="{ disabled: !refundForm.requestId }"
    :title="$t('tenant.commerce.createRefund')"
    @cancel="onCancel"
    @ok="submit"
  >
    <a-alert
      v-if="refundOffline"
      class="mb-4"
      :message="$t('tenant.commerce.offlineRefundHint')"
      show-icon
      type="info"
    />
    <!-- 已登记的退款号只能按原金额和原因重试。新退款仍可更改。 -->
    <a-form
      :disabled="submitting || !refundForm.requestId || !!target?.requestId"
      layout="vertical"
    >
      <a-form-item :label="$t('tenant.commerce.refundAmountCents')" required>
        <a-input-number v-model:value="refundForm.amountCents" :min="1" style="width: 100%" />
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.refundReason')">
        <a-textarea v-model:value="refundForm.reason" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
