<script lang="ts" setup>
import { computed, ref, watch } from "vue";

import { message } from "ant-design-vue";

import { type GenApi } from "#/api/dev/gen";

defineOptions({ name: "PreviewPanel" });

const props = defineProps<{
  executeLoading?: boolean;
  files: GenApi.PreviewFile[];
  previewLoading?: boolean;
}>();

const emit = defineEmits<{
  execute: [];
  preview: [];
}>();

const activePath = ref("");

const activeFile = computed(
  () => props.files.find((file) => file.path === activePath.value) || props.files[0],
);

watch(
  () => props.files,
  (files) => {
    if (files.length > 0 && !files.some((file) => file.path === activePath.value)) {
      activePath.value = files[0]?.path || "";
    }
  },
  { immediate: true },
);

async function handleCopy() {
  if (!activeFile.value?.content) return;
  await navigator.clipboard.writeText(activeFile.value.content);
  message.success("复制成功");
}
</script>

<template>
  <div class="preview-panel">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <div class="text-base font-medium">预览生成</div>
        <div class="mt-1 text-xs text-gray-500">先预览代码，再确认写入到项目目录。</div>
      </div>
      <a-space>
        <a-button :loading="previewLoading" @click="emit('preview')">预览代码</a-button>
        <a-button :loading="executeLoading" type="primary" @click="emit('execute')">
          执行生成
        </a-button>
      </a-space>
    </div>

    <a-empty v-if="files.length === 0" description="还没有预览文件，请点击预览代码" />
    <template v-else>
      <a-tabs v-model:active-key="activePath">
        <a-tab-pane v-for="file in files" :key="file.path" :tab="file.name" />
      </a-tabs>

      <div class="preview-panel__path">
        <span>{{ activeFile?.path }}</span>
        <a-button size="small" @click="handleCopy">复制</a-button>
      </div>
      <pre class="preview-panel__code">{{ activeFile?.content }}</pre>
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
