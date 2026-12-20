<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { reactive, ref, watch } from 'vue';

import {
  createNamespaceLinkApi,
  deleteNamespaceLinkApi,
  getPublicNamespacesApi,
} from '#/api/config-center';
import { $t } from '#/locales';

import { confirmDelete, useConfigSave } from '../use-config-save';
defineOptions({ name: 'ConfigSharedNamespaceDialog' });
const props = defineProps<{
  clusterId?: string;
  links: ConfigCenterApi.NamespaceLink[];
  reload: () => Promise<void>;
}>();
const sharedOpen = defineModel<boolean>('open', { default: false });
const { saving, withSave } = useConfigSave();

const sharedForm = reactive({ namespaceName: '', sourceNamespaceId: '' });

const publicNamespaces = ref<ConfigCenterApi.NamespaceLink[]>([]);

watch(sharedOpen, async (value) => {
  if (!value || !props.clusterId) return;
  Object.assign(sharedForm, { namespaceName: '', sourceNamespaceId: '' });
  publicNamespaces.value = [];
  const result = await getPublicNamespacesApi(props.clusterId);
  publicNamespaces.value = result.items;
});

async function saveShared() {
  await withSave(
    () => createNamespaceLinkApi({ ...sharedForm, status: 1, targetClusterId: props.clusterId }),
    () => (sharedOpen.value = false),
    props.reload,
  );
}
</script>
<template>
  <a-modal
    centered
    v-model:open="sharedOpen"
    :confirm-loading="saving"
    :title="$t('config-center.config.linkSharedNamespace')"
    @ok="saveShared"
  >
    <a-alert
      class="mb-4"
      :description="$t('config-center.config.sharedNamespaceDescription')"
      :message="$t('config-center.config.featureDescription')"
      show-icon
      type="info"
    />
    <a-form layout="vertical">
      <a-form-item
        :label="$t('config-center.config.sourceNamespace')"
        required
        data-field="sourceNamespaceId"
        data-field-resource="config-center:link"
      >
        <a-select
          v-model:value="sharedForm.sourceNamespaceId"
          :options="
            publicNamespaces.map((item) => ({
              label: `${item.sourceAppName} / ${item.sourceNamespaceName}`,
              value: item.sourceNamespaceId,
            }))
          "
          @change="
            (value: string) =>
              (sharedForm.namespaceName =
                publicNamespaces.find((item) => item.sourceNamespaceId === value)?.namespaceName ||
                '')
          "
        />
      </a-form-item>
      <a-form-item
        :label="$t('config-center.config.localAlias')"
        required
        data-field="namespaceName"
        data-field-resource="config-center:link"
      >
        <a-input v-model:value="sharedForm.namespaceName" />
      </a-form-item>
    </a-form>
    <a-divider>{{ $t('config-center.config.linked') }}</a-divider>
    <a-list size="small" :data-source="links">
      <template #renderItem="{ item }">
        <a-list-item>
          <span>
            {{ item.namespaceName }} ← {{ item.sourceAppName }}/{{ item.sourceNamespaceName }}
          </span>
          <a-button
            danger
            size="small"
            type="link"
            @click="
              confirmDelete(
                $t('config-center.config.unlinkConfirm'),
                () => deleteNamespaceLinkApi(item.id),
                props.reload,
              )
            "
          >
            {{ $t('config-center.common.delete') }}
          </a-button>
        </a-list-item>
      </template>
    </a-list>
  </a-modal>
</template>
