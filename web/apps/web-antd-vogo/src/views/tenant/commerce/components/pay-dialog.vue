<script lang="ts" setup>
import type { CommerceApi } from '#/api/platform/commerce';

import { reactive, watch } from 'vue';

import { message } from 'ant-design-vue';

import { payCommerceOrderApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

import { OFFLINE_PROVIDER } from '../commerce-options';

defineOptions({ name: 'CommercePayDialog' });

const props = defineProps<{
  /** 可人工确认收款的渠道；父页面在没有渠道时不打开弹窗。 */
  channels: CommerceApi.PaymentChannel[];
  record?: CommerceApi.Order;
}>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });

const { modalProps, submit, submitting } = useModalSubmit(open, handlePay, () => props.record?.id);
const payForm = reactive({
  orderId: '',
  orderNo: '',
  provider: '',
  remark: '',
  voucherNo: '',
});

watch(open, (value) => {
  const order = props.record;
  if (!value || !order) return;
  const defaultChannel =
    props.channels.find((channel) => channel.code === OFFLINE_PROVIDER) ?? props.channels[0];
  Object.assign(payForm, {
    orderId: order.id,
    orderNo: order.orderNo,
    provider: defaultChannel?.code ?? '',
    remark: '',
    voucherNo: '',
  });
});

async function handlePay(close: () => void) {
  if (!payForm.provider) {
    message.warning($t('tenant.commerce.selectPaymentChannel'));
    return;
  }
  const voucherNo = payForm.voucherNo.trim();
  if (!voucherNo) {
    message.warning($t('tenant.commerce.validateVoucherNo'));
    return;
  }
  await payCommerceOrderApi({
    orderId: payForm.orderId,
    provider: payForm.provider,
    remark: payForm.remark.trim(),
    voucherNo,
  });
  message.success($t('tenant.commerce.paymentConfirmSuccess'));
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('tenant.commerce.confirmPayment')"
    @ok="submit"
  >
    <a-alert
      class="mb-4"
      :message="$t('tenant.commerce.confirmPaymentHint')"
      show-icon
      type="info"
    />
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('tenant.commerce.orderNo')">
        <a-input v-model:value="payForm.orderNo" disabled />
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.paymentChannel')" required>
        <a-select
          v-model:value="payForm.provider"
          :placeholder="$t('tenant.commerce.selectPaymentChannel')"
        >
          <a-select-option v-for="channel in channels" :key="channel.code" :value="channel.code">
            {{ channel.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.voucherNo')" required>
        <a-input
          v-model:value="payForm.voucherNo"
          allow-clear
          :maxlength="128"
          :placeholder="$t('tenant.commerce.voucherNoPlaceholder')"
        />
      </a-form-item>
      <a-form-item :label="$t('tenant.common.remark')">
        <a-textarea v-model:value="payForm.remark" :maxlength="500" :rows="3" show-count />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
