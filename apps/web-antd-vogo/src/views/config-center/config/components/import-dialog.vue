<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { ref } from 'vue';

import { message } from 'ant-design-vue';

import { importConfigItemsApi } from '#/api/config-center';
import { $t } from '#/locales';
defineOptions({ name: 'ConfigImportDialog' });
const props = defineProps<{ namespaceId?: string; reload: () => Promise<void> }>();
// 与服务端 configItemImportLimit、configItemNamespaceLimit、configItemValueMaxBytes、configNamespaceMaxBytes 一致；
// 超出时服务端同样拒绝，这里提前提示。
const IMPORT_ITEM_LIMIT = 2000;
const NAMESPACE_ITEM_LIMIT = 5000;
const VALUE_SIZE_LIMIT = '64 KiB';
const NAMESPACE_SIZE_LIMIT = '8 MiB';
// 导入格式示例；放在脚本里，模板属性里的 JSON 双引号会让 oxfmt 与 eslint 的 vue/html-quotes 互相改写。
const IMPORT_PLACEHOLDER =
  '[{"key":"timeout","value":"3000","valueType":"number","isSecret":false}]';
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
  if (parsed.length > IMPORT_ITEM_LIMIT) {
    message.error($t('config-center.config.importTooMany', { limit: IMPORT_ITEM_LIMIT }));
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
    centered
    v-model:open="importOpen"
    :title="$t('config-center.config.importConfiguration')"
    @ok="handleImport"
  >
    <a-alert
      class="mb-3"
      :message="
        $t('config-center.config.importTip', {
          importLimit: IMPORT_ITEM_LIMIT,
          namespaceLimit: NAMESPACE_ITEM_LIMIT,
          namespaceSize: NAMESPACE_SIZE_LIMIT,
          valueLimit: VALUE_SIZE_LIMIT,
        })
      "
      show-icon
      type="info"
    /><a-textarea
      v-model:value="importText"
      class="font-mono"
      :rows="12"
      :placeholder="IMPORT_PLACEHOLDER"
    /><a-checkbox v-model:checked="importReplace" class="mt-3">
      {{ $t('config-center.config.overwriteSameKey') }}
    </a-checkbox>
  </a-modal>
</template>
