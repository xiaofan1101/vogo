<script setup lang="ts">
import type { FlowDelegation } from '#/api/flow-center';

import { computed, ref, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { getFlowDelegationApi, updateFlowDelegationApi } from '#/api/flow-center';
import { createFutureDateRangePresets } from '#/utils/date-picker-presets';
import { interfaceNow } from '#/utils/interface-time';

import { t } from '../helpers';
import ActorSelect from './actor-select.vue';
defineOptions({ name: 'FlowDelegation' });
const open = defineModel<boolean>('open', { required: true });
const user = useUserStore();
const saving = ref(false);
const form = ref<FlowDelegation>({
  delegateId: '',
  startsAt: '',
  endsAt: '',
  enabled: true,
  revision: 0,
});
const range = ref<[string, string]>();
const futureDateRangePresets = computed(() => createFutureDateRangePresets());
watch(
  () => open.value,
  async (v) => {
    if (!v) return;
    form.value = await getFlowDelegationApi();
    if (form.value.revision) {
      range.value = [form.value.startsAt, form.value.endsAt];
    } else {
      form.value.enabled = true;
      range.value = [
        interfaceNow().format('YYYY-MM-DDTHH:mm:ssZ'),
        interfaceNow().add(7, 'day').format('YYYY-MM-DDTHH:mm:ssZ'),
      ];
    }
  },
);
async function save() {
  if (!range.value) return;
  saving.value = true;
  try {
    await updateFlowDelegationApi({
      ...form.value,
      startsAt: range.value[0],
      endsAt: range.value[1],
    });
    message.success(t('saved'));
    open.value = false;
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="open"
    :title="t('delegation')"
    :confirm-loading="saving"
    @ok="save"
  >
    <a-alert class="mb-5" show-icon :message="t('delegationHint')" />
    <a-form layout="vertical">
      <a-form-item :label="t('delegateTo')" required>
        <ActorSelect
          v-model:value="form.delegateId"
          purpose="handle"
          :exclude="[String(user.userInfo?.userId)]"
        /> </a-form-item
      ><a-form-item :label="t('effectiveTime')" required>
        <a-range-picker
          v-model:value="range"
          :presets="futureDateRangePresets"
          show-time
          format="YYYY-MM-DD HH:mm:ss"
          value-format="YYYY-MM-DDTHH:mm:ssZ"
          class="w-full"
        /> </a-form-item
      ><a-form-item :label="t('enabled')">
        <a-switch v-model:checked="form.enabled" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
