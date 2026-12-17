<script lang="ts" setup>
import { ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

const props = defineProps<{ name: string; preview?: boolean; src: string }>();
const failed = ref(false);

// 刷新后同一文件可能换了签名地址，允许新地址重新加载。
watch(
  () => props.src,
  () => {
    failed.value = false;
  },
);
</script>

<template>
  <span class="list-thumbnail" :title="name">
    <span v-if="failed" role="img" :aria-label="name">
      <IconifyIcon aria-hidden="true" class="size-5" icon="lucide:image-off" />
    </span>
    <a-image
      v-else-if="preview"
      :alt="name"
      :src="src"
      width="100%"
      height="100%"
      @error="failed = true"
    />
    <img v-else :alt="name" loading="lazy" :src="src" @error="failed = true" />
  </span>
</template>

<style scoped>
.list-thumbnail {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  vertical-align: middle;
  color: var(--ant-color-text-secondary);
  background: var(--ant-color-fill-tertiary);
}

.list-thumbnail :deep(img) {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
