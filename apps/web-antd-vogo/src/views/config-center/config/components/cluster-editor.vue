<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, watch } from 'vue';

import { createConfigClusterApi, updateConfigClusterApi } from '#/api/config-center';
import { $t } from '#/locales';

import { useConfigSave } from '../use-config-save';
defineOptions({ name: 'ConfigClusterEditor' });
const props = defineProps<{
  environmentId?: string;
  record?: ConfigCenterApi.Cluster;
  reload: () => Promise<void>;
}>();
const clusterOpen = defineModel<boolean>('open', { default: false });
const { saving, withSave } = useConfigSave();

const clusterForm = reactive({ code: '', dataCenter: '', id: '', name: '', sort: 0, status: 1 });

watch(clusterOpen, (value) => {
  if (!value) return;
  const record = props.record;
  Object.assign(clusterForm, {
    code: record?.code ?? '',
    dataCenter: record?.dataCenter ?? '',
    id: record?.id ?? '',
    name: record?.name ?? '',
    sort: record?.sort ?? 0,
    status: record?.status ?? 1,
  });
});

async function saveCluster() {
  await withSave(
    () => {
      const { id: recordId, ...writeFields } = {
        ...clusterForm,
        environmentId: props.environmentId,
      };
      return recordId
        ? updateConfigClusterApi({ ...writeFields, id: recordId })
        : createConfigClusterApi(writeFields);
    },
    () => (clusterOpen.value = false),
    props.reload,
  );
}
</script>
<template>
  <a-modal
    centered
    v-model:open="clusterOpen"
    :confirm-loading="saving"
    :title="
      clusterForm.id
        ? $t('config-center.config.editCluster')
        : $t('config-center.config.createCluster')
    "
    @ok="saveCluster"
  >
    <a-form layout="vertical">
      <a-form-item
        :label="$t('config-center.config.clusterCode')"
        required
        data-field="code"
        data-field-resource="config-center:cluster"
      >
        <a-input
          v-model:value="clusterForm.code"
          :disabled="!!clusterForm.id"
          :placeholder="$t('config-center.config.clusterCodePlaceholder')"
        />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.clusterName')"
        required
        data-field="name"
        data-field-resource="config-center:cluster"
      >
        <a-input v-model:value="clusterForm.name" />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.common.dataCenter')"
        data-field="dataCenter"
        data-field-resource="config-center:cluster"
      >
        <a-input
          v-model:value="clusterForm.dataCenter"
          :disabled="!!clusterForm.id"
          :placeholder="$t('config-center.config.dataCenterPlaceholder')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
