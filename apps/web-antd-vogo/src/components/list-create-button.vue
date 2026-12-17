<script lang="ts" setup>
import { IconifyIcon } from '@vben/icons';

defineOptions({ name: 'ListCreateButton' });
</script>

<template>
  <a-button type="primary">
    <template #icon><IconifyIcon icon="lucide:plus" /></template>
    <slot></slot>
  </a-button>
</template>
