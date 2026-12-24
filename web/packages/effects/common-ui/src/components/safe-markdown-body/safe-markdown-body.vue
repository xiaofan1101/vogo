<script lang="ts" setup>
import { computed } from 'vue';

import { renderSafeMarkdown } from '../../../../../utils/src/safe-markdown';

const props = defineProps<{
  content: string;
  /** 文档排版：标题带锚点，代码块着色。 */
  document?: boolean;
  sourceLines?: boolean;
}>();

// 只接受 Markdown 原文。转换器转义原始 HTML 并限制链接地址，调用方不能传入渲染后的 HTML。
const html = computed(() =>
  renderSafeMarkdown(props.content, {
    document: props.document,
    sourceLines: props.sourceLines,
  }),
);
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div v-html="html"></div>
</template>
