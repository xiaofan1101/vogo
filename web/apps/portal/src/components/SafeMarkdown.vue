<script lang="ts" setup>
import SafeMarkdownBody from '../../../../packages/effects/common-ui/src/components/safe-markdown-body/safe-markdown-body.vue';

defineOptions({ name: 'SafeMarkdown' });

defineProps<{ content: string }>();
</script>

<template>
  <article class="markdown-body">
    <slot></slot>
    <SafeMarkdownBody :content="content" document />
  </article>
</template>
