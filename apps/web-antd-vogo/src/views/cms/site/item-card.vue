<script lang="ts" setup>
import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineOptions({ name: 'CmsSiteItemCard' });

defineProps<{ index: number; total: number }>();
const emit = defineEmits<{ move: [delta: number]; remove: [] }>();
</script>

<template>
  <div class="site-item">
    <div class="site-item-head">
      <span class="text-xs font-medium text-muted-foreground">
        {{ $t('cms.site.itemIndex', { index: index + 1 }) }}
      </span>
      <div class="flex items-center">
        <a-tooltip :title="$t('cms.site.moveUp')">
          <a-button
            :aria-label="$t('cms.site.moveUp')"
            :disabled="index === 0"
            size="small"
            type="text"
            @click="emit('move', -1)"
          >
            <template #icon><IconifyIcon icon="lucide:arrow-up" /></template>
          </a-button>
        </a-tooltip>
        <a-tooltip :title="$t('cms.site.moveDown')">
          <a-button
            :aria-label="$t('cms.site.moveDown')"
            :disabled="index === total - 1"
            size="small"
            type="text"
            @click="emit('move', 1)"
          >
            <template #icon><IconifyIcon icon="lucide:arrow-down" /></template>
          </a-button>
        </a-tooltip>
        <a-tooltip :title="$t('cms.site.remove')">
          <a-button
            :aria-label="$t('cms.site.remove')"
            danger
            size="small"
            type="text"
            @click="emit('remove')"
          >
            <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
          </a-button>
        </a-tooltip>
      </div>
    </div>
    <slot></slot>
  </div>
</template>

<style scoped>
.site-item {
  padding: 8px 14px 4px;
  margin-bottom: 12px;
  background: hsl(var(--muted) / 40%);
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
}

.site-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
}

.site-item :deep(.ant-form-item) {
  margin-bottom: 12px;
}
</style>
