<script lang="ts" setup>
import type { CommerceApi } from '#/api/platform/commerce';

import { reactive, watch } from 'vue';

import { message } from 'ant-design-vue';

import { applyCommerceInvoiceApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'CommerceInvoiceApplyDialog' });

const props = defineProps<{ record?: CommerceApi.Order }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { modalProps, submit, submitting } = useModalSubmit(
  open,
  handleInvoiceApply,
  () => props.record?.id,
);

const invoiceForm = reactive({
  orderId: '',
  remark: '',
  taxNo: '',
  title: '',
});

watch(open, (value) => {
  const order = props.record;
  if (!value || !order) return;
  Object.assign(invoiceForm, { orderId: order.id, remark: '', taxNo: '', title: order.tenantName });
});

async function handleInvoiceApply(close: () => void) {
  await applyCommerceInvoiceApi({ ...invoiceForm });
  message.success($t('tenant.commerce.invoiceApplySubmitted'));
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('tenant.commerce.applyInvoice')"
    @ok="submit"
  >
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('tenant.commerce.invoiceTitle')" required>
        <a-input v-model:value="invoiceForm.title" />
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.taxNo')">
        <a-input v-model:value="invoiceForm.taxNo" />
      </a-form-item>
      <a-form-item :label="$t('tenant.common.remark')">
        <a-textarea v-model:value="invoiceForm.remark" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
