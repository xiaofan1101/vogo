<script lang="ts" setup>
import type { CommerceApi } from '#/api/platform/commerce';

import { reactive, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createCommerceContractApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'CommerceContractDialog' });

const props = defineProps<{ record?: CommerceApi.Order }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { modalProps, submit, submitting } = useModalSubmit(
  open,
  handleContractSave,
  () => props.record?.id,
);

const contractForm = reactive({
  attachmentUrl: '',
  name: '',
  orderId: '',
  remark: '',
  status: 'draft',
});

watch(open, (value) => {
  const order = props.record;
  if (!value || !order) return;
  Object.assign(contractForm, {
    attachmentUrl: '',
    name: $t('tenant.commerce.contractDefaultName', {
      package: order.packageName,
      tenant: order.tenantName,
    }),
    orderId: order.id,
    remark: '',
    status: 'draft',
  });
});

async function handleContractSave(close: () => void) {
  await createCommerceContractApi({ ...contractForm });
  message.success($t('tenant.commerce.contractSaved'));
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('tenant.commerce.contractSave')"
    @ok="submit"
  >
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('tenant.commerce.contractName')" required>
        <a-input v-model:value="contractForm.name" />
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.attachmentUrl')">
        <a-input v-model:value="contractForm.attachmentUrl" />
      </a-form-item>
      <a-form-item :label="$t('tenant.common.status')">
        <a-tag color="default">{{ $t('tenant.commerce.draft') }}</a-tag>
      </a-form-item>
      <a-form-item :label="$t('tenant.common.remark')">
        <a-textarea v-model:value="contractForm.remark" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
