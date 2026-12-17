<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, ref } from 'vue';

import { saveConfigEnvironmentApi } from '#/api/config-center';
import { $t } from '#/locales';

import { useConfigSave } from '../use-config-save';
defineOptions({ name: 'ConfigEnvironmentEditor' });
const props = defineProps<{ appId?: string; reload: () => Promise<void> }>();
const { saving, withSave } = useConfigSave();
const environmentOpen = ref(false);

const environmentForm = reactive({
  code: '',
  id: '',
  name: '',
  requireApproval: false,
  sort: 0,
  status: 1,
});

function openEnvironment(record?: ConfigCenterApi.Environment) {
  Object.assign(environmentForm, {
    code: record?.code ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    requireApproval: record?.requireApproval ?? false,
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
  });
  environmentOpen.value = true;
}

async function saveEnvironment() {
  await withSave(
    () => saveConfigEnvironmentApi({ ...environmentForm, appId: props.appId }),
    () => (environmentOpen.value = false),
    props.reload,
  );
}

defineExpose({ open: openEnvironment });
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
