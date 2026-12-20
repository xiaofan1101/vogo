<script lang="ts" setup>
import type { TenantPackageApi } from '#/api/tenant/package';
import type { TenantApi } from '#/api/tenant/tenant';

import { reactive } from 'vue';

import { message } from 'ant-design-vue';

import { createCommerceOrderApi } from '#/api/platform/commerce';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';

defineOptions({ name: 'CommerceOrderCreateDialog' });

defineProps<{
  packageOptions: TenantPackageApi.Item[];
  tenantOptions: TenantApi.Item[];
}>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { modalProps, submit, submitting } = useModalSubmit(open, handleCreateOrder);

// 关掉再打开时保留上次填写的内容，便于连续给几个租户下单。
const orderForm = reactive({
  months: 12,
  packageId: undefined as string | undefined,
  subject: '',
  tenantId: undefined as string | undefined,
  unitAmountCents: 0,
});

async function handleCreateOrder(close: () => void) {
  await createCommerceOrderApi({ ...orderForm });
  message.success($t('tenant.commerce.orderCreated'));
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('tenant.commerce.createOrder')"
    @ok="submit"
  >
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('tenant.common.tenant')" required>
        <a-select
          v-model:value="orderForm.tenantId"
          :placeholder="$t('tenant.commerce.selectTenant')"
        >
          <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
            {{ tenant.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('tenant.common.package')" required>
        <a-select
          v-model:value="orderForm.packageId"
          :placeholder="$t('tenant.commerce.selectPackage')"
        >
          <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
            {{ pkg.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('tenant.common.month')" required>
        <a-input-number v-model:value="orderForm.months" :min="1" style="width: 100%" />
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.monthlyAmount')">
        <a-input-number v-model:value="orderForm.unitAmountCents" :min="0" style="width: 100%" />
      </a-form-item>
      <a-form-item :label="$t('tenant.commerce.orderSubject')">
        <a-input v-model:value="orderForm.subject" allow-clear />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
