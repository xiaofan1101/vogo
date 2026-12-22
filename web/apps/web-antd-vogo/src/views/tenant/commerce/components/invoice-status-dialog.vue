<script lang="ts" setup>
import type { CommerceApi } from '#/api/platform/commerce';

import { reactive, watch } from 'vue';

import { message } from 'ant-design-vue';

import { updateCommerceInvoiceStatusApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

import { useCommerceStatusMaps } from '../commerce-options';

defineOptions({ name: 'CommerceInvoiceStatusDialog' });

const props = defineProps<{ record?: CommerceApi.Invoice; status: string }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { modalProps, submit, submitting } = useModalSubmit(
  open,
  handleInvoiceStatus,
  () => props.record?.id,
);

const { invoiceStatusMap } = useCommerceStatusMaps();
const invoiceStatusForm = reactive({
  attachmentId: '',
  fileUrl: '',
  id: '',
  invoiceNo: '',
  remark: '',
  status: '',
});

watch(open, (value) => {
  const invoice = props.record;
  if (!value || !invoice) return;
  const issuing = props.status === 'issued';
  Object.assign(invoiceStatusForm, {
    attachmentId: issuing ? invoice.attachmentId : '',
    fileUrl: issuing ? invoice.fileUrl : '',
    id: invoice.id,
    invoiceNo: issuing ? invoice.invoiceNo : '',
    remark: '',
    status: props.status,
  });
});

async function handleInvoiceStatus(close: () => void) {
  if (invoiceStatusForm.status === 'issued' && !invoiceStatusForm.invoiceNo.trim()) {
    message.warning($t('tenant.commerce.validateInvoiceNo'));
    return;
  }
  await updateCommerceInvoiceStatusApi({ ...invoiceStatusForm });
  message.success($t('tenant.commerce.invoiceStatusUpdated'));
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('tenant.commerce.invoiceStatusTransition')"
    @ok="submit"
  >
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('tenant.commerce.targetStatus')">
        <a-tag :color="invoiceStatusMap[invoiceStatusForm.status]?.color">
          {{ invoiceStatusMap[invoiceStatusForm.status]?.text }}
        </a-tag>
      </a-form-item>
      <a-form-item
        v-if="invoiceStatusForm.status === 'issued'"
        :label="$t('tenant.commerce.invoiceNo')"
        required
      >
        <a-input v-model:value="invoiceStatusForm.invoiceNo" allow-clear />
      </a-form-item>
      <a-form-item
        v-if="invoiceStatusForm.status === 'issued'"
        :label="$t('tenant.commerce.attachmentId')"
      >
        <a-input
          v-model:value="invoiceStatusForm.attachmentId"
          allow-clear
          :placeholder="$t('tenant.commerce.attachmentIdPlaceholder')"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item
        v-if="invoiceStatusForm.status === 'issued'"
        :label="$t('tenant.commerce.electronicFileUrl')"
      >
        <a-input v-model:value="invoiceStatusForm.fileUrl" allow-clear />
      </a-form-item>
      <a-form-item :label="$t('tenant.common.remark')">
        <a-textarea v-model:value="invoiceStatusForm.remark" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
