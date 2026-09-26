<script setup lang="ts">
import { ref } from 'vue';

import { message } from 'ant-design-vue';

import { importConfigItemsApi } from '#/api/config-center';
import { type ConfigCenterApi } from '#/api/config-center';
import { $t } from '#/locales';
defineOptions({ name: 'ConfigImportDialog' });
const props = defineProps<{ namespaceId?: string; reload: () => Promise<void> }>();
const importOpen = ref(false);

const importText = ref('');

const importReplace = ref(false);

async function handleImport() {
  if (!props.namespaceId) return;
  let parsed: ConfigCenterApi.ImportItem[];
  try {
    parsed = JSON.parse(importText.value);
    if (!Array.isArray(parsed)) {
      throw new TypeError($t('config-center.config.importArrayRequired'));
    }
  } catch (error) {
    message.error(error instanceof Error ? error.message : $t('config-center.config.invalidJson'));
    return;
  }
  const result = await importConfigItemsApi(props.namespaceId, parsed, importReplace.value);
  message.success($t('config-center.config.importSuccess', { total: result.count }));
  importOpen.value = false;
  await props.reload();
}

defineExpose({
  open: () => {
    importOpen.value = true;
  },
});
</script>
<template>
  <a-modal
    v-model:open="importOpen"
    :title="$t('config-center.config.importConfiguration')"
    @ok="handleImport"
  >
    <a-alert
      class="mb-3"
      :message="$t('config-center.config.importTip')"
      show-icon
      type="info"
    /><a-textarea
      v-model:value="importText"
      class="font-mono"
      :rows="12"
      placeholder="[{&quot;key&quot;:&quot;timeout&quot;,&quot;value&quot;:&quot;3000&quot;,&quot;valueType&quot;:&quot;number&quot;,&quot;isSecret&quot;:false}]"
    /><a-checkbox v-model:checked="importReplace" class="mt-3">
      {{ $t('config-center.config.overwriteSameKey') }}
    </a-checkbox>
  </a-modal>
</template>
