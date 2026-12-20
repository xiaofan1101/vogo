<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, watch } from 'vue';

import { createConfigEnvironmentApi, updateConfigEnvironmentApi } from '#/api/config-center';
import { $t } from '#/locales';

import { useConfigSave } from '../use-config-save';
defineOptions({ name: 'ConfigEnvironmentEditor' });
const props = defineProps<{
  appId?: string;
  record?: ConfigCenterApi.Environment;
  reload: () => Promise<void>;
}>();
const environmentOpen = defineModel<boolean>('open', { default: false });
const { saving, withSave } = useConfigSave();

const environmentForm = reactive({
  code: '',
  id: '',
  name: '',
  requireApproval: false,
  sort: 0,
  status: 1,
});

watch(environmentOpen, (value) => {
  if (!value) return;
  const record = props.record;
  Object.assign(environmentForm, {
    code: record?.code ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    requireApproval: record?.requireApproval ?? false,
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
  });
});

async function saveEnvironment() {
  await withSave(
    () => {
      const { id: recordId, ...writeFields } = { ...environmentForm, appId: props.appId };
      return recordId
        ? updateConfigEnvironmentApi({ ...writeFields, id: recordId })
        : createConfigEnvironmentApi(writeFields);
    },
    () => (environmentOpen.value = false),
    props.reload,
  );
}
</script>
<template>
  <a-modal
    centered
    v-model:open="environmentOpen"
    :confirm-loading="saving"
    :title="
      environmentForm.id
        ? $t('config-center.config.editEnvironment')
        : $t('config-center.config.createEnvironment')
    "
    @ok="saveEnvironment"
  >
    <a-form layout="vertical">
      <a-form-item
        :label="$t('config-center.config.environmentCode')"
        required
        data-field="code"
        data-field-resource="config-center:environment"
      >
        <a-input
          v-model:value="environmentForm.code"
          :disabled="!!environmentForm.id"
          :placeholder="$t('config-center.config.environmentCodePlaceholder')"
        />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.environmentName')"
        required
        data-field="name"
        data-field-resource="config-center:environment"
      >
        <a-input v-model:value="environmentForm.name" />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.releaseApproval')"
        data-field="requireApproval"
        data-field-resource="config-center:environment"
      >
        <a-switch v-model:checked="environmentForm.requireApproval" /><span
          class="ms-2 text-gray-500"
          >{{ $t('config-center.config.releaseApprovalTip') }}</span
        >
      </a-form-item>
    </a-form>
  </a-modal>
</template>
