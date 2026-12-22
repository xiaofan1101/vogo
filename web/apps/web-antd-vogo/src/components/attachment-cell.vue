<script setup lang="ts">
import { computed } from 'vue';

import { isWebUrl } from '#/utils/web-url';

import ListThumbnail from './list-thumbnail.vue';

defineOptions({ name: 'AttachmentCell' });

const props = defineProps<{
  /** 多值列只传第一个附件的名称、签名地址以及附件总数。 */
  count?: number;
  kind: 'file' | 'image';
  name: string;
  url?: string;
}>();

// 本地存储返回站内下载路径，对象存储返回绝对地址。
const src = computed(() => {
  const url = props.url;
  return url && (isWebUrl(url) || /^\/(?![\\/])/.test(url)) ? url : '';
});
</script>

<template>
  <span v-if="src || name" class="inline-flex max-w-full items-center gap-2 align-middle">
    <ListThumbnail
      v-if="kind === 'image' && src"
      :name="name"
      :src="src"
      class="size-9 shrink-0 rounded"
      preview
    />
    <a v-else-if="src" :href="src" :title="name" class="truncate" rel="noopener noreferrer">{{
      name
    }}</a>
    <span v-else class="truncate">{{ name }}</span>
    <a-tag v-if="count && count > 1" class="shrink-0">{{ count }}</a-tag>
  </span>
</template>
