<script lang="ts" setup>
import type { GenApi } from '#/api/dev/gen';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { $t } from '#/locales';

defineOptions({ name: 'PreviewPanel' });

const props = defineProps<{
  executeLoading?: boolean;
  files: GenApi.PreviewFile[];
  previewLoading?: boolean;
}>();

const emit = defineEmits<{
  execute: [];
  preview: [];
}>();

const activePath = ref('');

const activeFile = computed(
  () => props.files.find((file) => file.path === activePath.value) || props.files[0],
);

watch(
  () => props.files,
  (files) => {
    if (files.length > 0 && !files.some((file) => file.path === activePath.value)) {
      activePath.value = files[0]?.path || '';
    }
  },
  { immediate: true },
);

async function handleCopy() {
  if (!activeFile.value?.content) return;
  await navigator.clipboard.writeText(activeFile.value.content);
  message.success($t('dev.texts.copiedSuccessfully'));
}
</script>

<template>
  <div class="preview-panel">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <div class="text-base font-medium">{{ $t('dev.texts.previewAndGenerate') }}</div>
        <div class="mt-1 text-xs text-gray-500">
          {{
            $t('dev.texts.previewTheCodeBeforeConfirmingThatItShouldBeWrittenToTheProjectDirectory')
          }}
        </div>
      </div>
      <a-space>
        <a-button :loading="previewLoading" :disabled="executeLoading" @click="emit('preview')">
          {{ $t('dev.texts.previewCode') }}
        </a-button>
        <a-button
          :loading="executeLoading"
          :disabled="previewLoading"
          type="primary"
          @click="emit('execute')"
        >
          {{ $t('dev.texts.generateCode') }}
        </a-button>
      </a-space>
    </div>

    <a-empty
      v-if="files.length === 0"
      :description="$t('dev.texts.noPreviewFilesYetClickPreviewCode')"
    />
    <template v-else>
      <a-tabs v-model:active-key="activePath">
        <a-tab-pane v-for="file in files" :key="file.path" :tab="file.name" />
      </a-tabs>

      <div class="preview-panel__path">
        <span>{{ activeFile?.path }}</span>
        <a-button size="small" @click="handleCopy">{{ $t('dev.texts.copy') }}</a-button>
      </div>
      <pre class="preview-panel__code" dir="ltr">{{ activeFile?.content }}</pre>
    </template>
  </div>
</template>

<style scoped>
.preview-panel__path {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  font-size: 12px;
  background: hsl(var(--muted));
  border: 1px solid hsl(var(--border));
  border-radius: 6px 6px 0 0;
}

.preview-panel__code {
  max-height: 640px;
  padding: 16px;
  margin: 0;
  overflow: auto;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre;
  border: 1px solid hsl(var(--border));
  border-top: 0;
  border-radius: 0 0 6px 6px;
}
</style>
