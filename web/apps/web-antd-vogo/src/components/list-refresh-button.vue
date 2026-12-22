<script setup lang="ts">
import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineOptions({ name: 'ListRefreshButton' });
defineProps<{ disabled?: boolean; loading: boolean }>();
</script>

<template>
  <a-button :loading="loading" :disabled="disabled || loading">
    <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
    {{ $t('common.refresh') }}
  </a-button>
</template>
