<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { saveConfigAppApi } from '#/api/config-center';
import { $t } from '#/locales';
defineOptions({ name: 'ConfigAppEditor' });
const props = defineProps<{ onSaved: (id: string, creating: boolean) => Promise<void> }>();
const saving = ref(false);
const appOpen = ref(false);

const appForm = reactive({ appId: '', description: '', id: '', name: '', owner: '', status: 1 });

function openApp(record?: ConfigCenterApi.App) {
  Object.assign(appForm, {
    appId: record?.appId ?? '',
    description: record?.description ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    owner: record?.owner ?? '',
    status: record?.status ?? 1,
  });
  appOpen.value = true;
}

async function saveApp() {
  const creating = !appForm.id;
  saving.value = true;
  try {
    const result = await saveConfigAppApi(appForm);
    message.success($t('config-center.common.saveSuccess'));
    appOpen.value = false;
    await props.onSaved(result.id, creating);
  } finally {
    saving.value = false;
  }
}

defineExpose({ open: openApp });
</script>
<template>
  <a-modal
    centered
    v-model:open="appOpen"
    :confirm-loading="saving"
    :title="
      appForm.id
        ? $t('config-center.config.editApplication')
        : $t('config-center.config.createApplication')
    "
    @ok="saveApp"
  >
    <a-form layout="vertical">
      <a-form-item
        :label="$t('config-center.config.applicationCode')"
        required
        data-field="appId"
        data-field-resource="config-center:app"
      >
        <a-input
          v-model:value="appForm.appId"
          :disabled="!!appForm.id"
          :placeholder="$t('config-center.config.applicationCodePlaceholder')"
        />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.applicationName')"
        required
        data-field="name"
        data-field-resource="config-center:app"
      >
        <a-input v-model:value="appForm.name" />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.owner')"
        data-field="owner"
        data-field-resource="config-center:app"
      >
        <a-input v-model:value="appForm.owner" />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.common.description')"
        data-field="description"
        data-field-resource="config-center:app"
      >
        <a-textarea v-model:value="appForm.description" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
