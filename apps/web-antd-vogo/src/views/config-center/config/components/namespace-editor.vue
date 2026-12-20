<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createConfigNamespaceApi, updateConfigNamespaceApi } from '#/api/config-center';
import { $t } from '#/locales';

import { useConfigSave } from '../use-config-save';
defineOptions({ name: 'ConfigNamespaceEditor' });
const props = defineProps<{
  cluster?: ConfigCenterApi.Cluster;
  parentLabel: string;
  record?: ConfigCenterApi.Namespace;
  reload: () => Promise<void>;
}>();
const namespaceOpen = defineModel<boolean>('open', { default: false });
const { saving, withSave } = useConfigSave();

const namespaceForm = reactive({
  format: 'properties',
  id: '',
  isPublic: false,
  name: '',
  remark: '',
  status: 1,
});

watch(namespaceOpen, (value) => {
  if (!value) return;
  const record = props.record;
  Object.assign(namespaceForm, {
    format: record?.format ?? 'properties',
    id: record?.id ?? '',
    isPublic: record?.isPublic ?? false,
    name: record?.name ?? '',
    remark: record?.remark ?? '',
    status: record?.status ?? 1,
  });
});

async function saveNamespace() {
  const clusterId = props.cluster?.id;
  if (!clusterId) {
    message.warning($t('config-center.config.selectContext'));
    return;
  }
  await withSave(
    () => {
      const { id: recordId, ...writeFields } = {
        ...namespaceForm,
        clusterId,
      };
      return recordId
        ? updateConfigNamespaceApi({ ...writeFields, id: recordId })
        : createConfigNamespaceApi(writeFields);
    },
    () => (namespaceOpen.value = false),
    props.reload,
  );
}
</script>
<template>
  <a-modal
    centered
    v-model:open="namespaceOpen"
    :confirm-loading="saving"
    :title="
      namespaceForm.id
        ? $t('config-center.config.editNamespace')
        : $t('config-center.config.createNamespace')
    "
    @ok="saveNamespace"
  >
    <a-form layout="vertical">
      <a-form-item :label="$t('config-center.config.location')">
        <a-input :value="parentLabel" disabled />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.common.name')"
        required
        data-field="name"
        data-field-resource="config-center:namespace"
      >
        <a-input
          v-model:value="namespaceForm.name"
          :disabled="!!namespaceForm.id"
          :placeholder="$t('config-center.config.namespaceNamePlaceholder')"
        />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.format')"
        data-field="format"
        data-field-resource="config-center:namespace"
      >
        <a-select
          v-model:value="namespaceForm.format"
          :disabled="!!namespaceForm.id"
          :options="
            ['properties', 'json', 'yaml', 'text'].map((value) => ({
              label: value,
              value,
            }))
          "
        />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.tenantShared')"
        data-field="isPublic"
        data-field-resource="config-center:namespace"
      >
        <a-switch v-model:checked="namespaceForm.isPublic" /><span class="ms-2 text-gray-500">{{
          $t('config-center.config.tenantSharedTip')
        }}</span>
      </a-form-item>
      <a-form-item
        :label="$t('config-center.common.remark')"
        data-field="remark"
        data-field-resource="config-center:namespace"
      >
        <a-textarea v-model:value="namespaceForm.remark" :rows="3" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
