<script lang="ts" setup>
import { computed } from 'vue';

import { renderSafeMarkdown } from '../../../../packages/utils/src/safe-markdown';

defineOptions({ name: 'SafeMarkdown' });

const props = defineProps<{ content: string }>();

// 只渲染 Markdown 转换器的输出。转换器会转义原始 HTML，并限制链接地址。
const html = computed(() => renderSafeMarkdown(props.content || ''));
</script>

<template>
  <article class="markdown-body">
    <slot></slot>
    <!-- eslint-disable-next-line vue/no-v-html -->
    <div v-html="html"></div>
  </article>
</template>
