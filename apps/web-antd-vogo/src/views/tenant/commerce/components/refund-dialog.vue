<script lang="ts" setup>
import type { RefundTarget } from '../commerce-options';

import type { CommerceApi } from '#/api/platform/commerce';

import { computed, ref, shallowReactive, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { createCommerceRefundApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'CommerceRefundDialog' });

const props = defineProps<{ target?: RefundTarget }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const user = useUserStore();
const orderKey = computed(() =>
  JSON.stringify([
    user.userInfo?.tenantId,
    user.userInfo?.userId,
    props.target?.tenantId,
    props.target?.orderId,
  ]),
);
const { modalProps, submit, submitting } = useModalSubmit(open, handleRefund, () => orderKey.value);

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

// 渠道超时前可能已经受理。只在此页面内存中保存原始请求，关窗或收起都不代表放弃。
const unresolved = shallowReactive(
  new Set<{
    data: CommerceApi.RefundCreateParams;
    order: string;
  }>(),
);
const retry = computed(() => {
  const id = props.target?.requestId;
  return [...unresolved].find(
    ({ order, data }) => order === orderKey.value && (!id || data.requestId === id),
  );
});

function initializeForm(clear = false) {
  const target = props.target;
  if (!target) return;
  refundOffline.value = target.offline;
  refundForm.value = retry.value
    ? { ...retry.value.data }
    : {
        amountCents: clear ? undefined : target.amountCents,
        orderId: target.orderId,
        reason: clear ? '' : target.reason,
        requestId: target.requestId ?? newRequestId(),
      };
}

watch([open, orderKey], ([visible, key], [wasOpen, previousKey]) => {
  if (!visible) return;
  // 切换操作账号后不能在旧订单的弹窗里提交新请求。
  if (wasOpen && key !== previousKey) {
    open.value = false;
    return;
  }
  initializeForm();
});

function discardRetry() {
  if (!open.value || submitting.value || props.target?.requestId || !retry.value) return;
  unresolved.delete(retry.value);
  initializeForm(true);
}

async function handleRefund(close: () => void) {
  const submitted = refundForm.value;
  const { amountCents, requestId } = submitted;
  if (!requestId) return;
  if (amountCents === undefined || amountCents <= 0) {
    message.warning($t('tenant.commerce.validateRefundAmount'));
    return;
  }
  const offline = refundOffline.value;
  // 订单和退款记录入口可以重试同一笔退款，始终按提交时的快照发送。
  const request = retry.value ?? { data: { ...submitted, amountCents }, order: orderKey.value };
  unresolved.add(request);
  const result = await createCommerceRefundApi(request.data);
  unresolved.delete(request);
  const current = refundForm.value;
  if (
    open.value &&
    orderKey.value === request.order &&
    current !== submitted &&
    current.requestId === requestId
  ) {
    // 收起后重开了同一笔退款。已受理的请求不能再提交，新退款必须重新填金额。
    if (props.target?.requestId) {
      current.requestId = '';
    } else {
      initializeForm(true);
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
    @ok="submit"
  >
    <a-alert
      v-if="refundOffline"
      class="mb-4"
      :message="$t('tenant.commerce.offlineRefundHint')"
      show-icon
      type="info"
    />
    <a-alert
      v-if="retry && !submitting"
      class="mb-4"
      :message="$t('tenant.commerce.refundOutcomeUnknown')"
      show-icon
      type="warning"
    >
      <template v-if="!target?.requestId" #description>
        <a-popconfirm
          :title="$t('tenant.commerce.discardRefundRetryConfirm')"
          @confirm="discardRetry"
        >
          <a-button danger size="small" type="link">
            {{ $t('tenant.commerce.discardRefundRetry') }}
          </a-button>
        </a-popconfirm>
      </template>
    </a-alert>
    <!-- 已提交的退款号只能按原金额和原因重试。 -->
    <a-form
      :disabled="submitting || !refundForm.requestId || !!target?.requestId || !!retry"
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
