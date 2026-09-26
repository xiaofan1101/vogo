<script setup lang="ts">
import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';
defineOptions({ name: 'MonitorPanelMessage' });
defineProps<{ denied?: boolean; emptyText?: string; failed?: boolean; loading?: boolean }>();
defineEmits<{ retry: [] }>();
</script>

<template>
  <div class="monitor-panel-message" role="status" :aria-busy="loading">
    <a-spin v-if="loading" size="small" />
    <IconifyIcon
      v-else
      :icon="
        failed
          ? 'lucide:cloud-off'
          : denied
            ? 'lucide:lock-keyhole'
            : 'lucide:chart-no-axes-combined'
      "
      aria-hidden="true"
    />
    <span>{{
      loading
        ? $t('monitor-dashboard.loading')
        : failed
          ? $t('monitor-dashboard.loadFailed')
          : denied
            ? $t('monitor-dashboard.noPermission')
            : emptyText || $t('monitor-dashboard.noSamples')
    }}</span>
    <a-button v-if="failed" type="link" size="small" @click="$emit('retry')">
      {{ $t('monitor-dashboard.retry') }}
    </a-button>
  </div>
</template>

<style scoped>
.monitor-panel-message {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: center;
  justify-content: center;
  min-height: 180px;
  padding: 24px;
  font-size: 0.875rem;
  line-height: 1.5;
  color: hsl(var(--muted-foreground));
  text-align: center;
}

.monitor-panel-message > svg {
  width: 24px;
  height: 24px;
  opacity: 0.6;
}
</style>
