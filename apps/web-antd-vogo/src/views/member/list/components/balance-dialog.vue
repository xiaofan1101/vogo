<script setup lang="ts">
import type { MemberApi } from '#/api/member/member';

import { reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { adjustMemberBalanceApi } from '#/api/member/member';
import { $t } from '#/locales';

defineOptions({ name: 'MemberBalanceDialog' });
const props = defineProps<{ record?: MemberApi.MemberItem; reload: () => Promise<void> }>();
const balanceOpen = defineModel<boolean>('open', { default: false });

const balanceSaving = ref(false);

const balanceTarget = ref<MemberApi.MemberItem>();

const balanceForm = reactive({ amount: undefined as number | undefined, bizNo: '', reason: '' });

watch(balanceOpen, (value) => {
  if (!value) return;
  balanceTarget.value = props.record;
  Object.assign(balanceForm, { amount: undefined, bizNo: '', reason: '' });
});

async function handleAdjustBalanceSubmit() {
  if (
    !balanceTarget.value ||
    !balanceForm.amount ||
    !balanceForm.bizNo.trim() ||
    !balanceForm.reason.trim()
  ) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  balanceSaving.value = true;
  try {
    await adjustMemberBalanceApi(
      balanceTarget.value.id,
      balanceForm.amount,
      balanceForm.bizNo.trim(),
      balanceForm.reason.trim(),
    );
    message.success($t('operations.common.operationSuccess'));
    balanceOpen.value = false;
    await props.reload();
  } finally {
    balanceSaving.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="balanceOpen"
    :confirm-loading="balanceSaving"
    :title="$t('operations.member.adjustBalance')"
    @ok="handleAdjustBalanceSubmit"
  >
    <a-descriptions :column="2" class="mb-4" bordered size="small">
      <a-descriptions-item :label="$t('operations.member.username')">
        {{ balanceTarget?.username || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('operations.member.currentBalance')">
        {{ balanceTarget?.balance ?? 0 }}
      </a-descriptions-item>
    </a-descriptions>
    <a-form layout="vertical">
      <a-form-item :label="$t('operations.member.adjustAmount')" required>
        <a-input-number v-model:value="balanceForm.amount" class="w-full" />
      </a-form-item>
      <a-form-item :label="$t('operations.member.bizNo')" required>
        <a-input v-model:value="balanceForm.bizNo" />
      </a-form-item>
      <a-form-item :label="$t('operations.common.reason')" required>
        <a-textarea v-model:value="balanceForm.reason" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
