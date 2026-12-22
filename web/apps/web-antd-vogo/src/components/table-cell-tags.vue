<script lang="ts" setup>
import { computed } from 'vue';

import { joinList } from '#/utils/list-text';

const props = defineProps<{
  color?: string;
  emptyText?: string;
  items?: Record<string, string> | string[];
}>();

const labels = computed(() =>
  Array.isArray(props.items)
    ? props.items
    : Object.entries(props.items ?? {}).map(([key, value]) => `${key}=${value}`),
);
</script>

<template>
  <div v-if="labels.length" class="flex min-w-0 gap-1 overflow-hidden" :title="joinList(labels)">
    <a-tag
      v-for="(label, index) in labels"
      :key="index"
      class="!me-0 min-w-0 truncate"
      :color="color"
      >{{ label }}</a-tag
    >
  </div>
  <span v-else-if="emptyText">{{ emptyText }}</span>
</template>
