<script lang="ts" setup>
import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineOptions({ name: 'CmsSiteItemCard' });

defineProps<{
  description?: string;
  expanded: boolean;
  index: number;
  name: string;
  total: number;
}>();
const emit = defineEmits<{ move: [delta: number]; remove: []; toggle: [] }>();
</script>

<template>
  <div class="site-item" :class="[{ 'is-expanded': expanded }]">
    <div
      :aria-expanded="expanded"
      class="site-item-head"
      data-item-head
      role="button"
      tabindex="0"
      @click="emit('toggle')"
      @keydown.enter.prevent="emit('toggle')"
      @keydown.space.prevent="emit('toggle')"
    >
      <IconifyIcon class="site-item-chevron" icon="lucide:chevron-right" />
      <span class="site-item-index">{{ index + 1 }}</span>
      <slot name="leading"></slot>
      <span class="site-item-name" :class="[{ 'is-empty': !name.trim() }]" data-item-name>
        {{ name.trim() || $t('cms.site.untitled') }}
      </span>
      <span class="site-item-description">{{ description?.trim() }}</span>
      <span class="flex flex-none items-center" @click.stop @keydown.stop>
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
      </span>
    </div>
    <div v-if="expanded" class="site-item-body">
      <slot></slot>
    </div>
  </div>
</template>

<style scoped>
.site-item {
  margin-bottom: 8px;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  transition: border-color 0.2s;
}

.site-item.is-expanded {
  border-color: hsl(var(--primary) / 60%);
}

.site-item-head {
  display: flex;
  gap: 10px;
  align-items: center;
  min-height: 44px;
  padding-block: 6px;
  padding-inline: 12px 8px;
  cursor: pointer;
  border-radius: 10px;
}

.site-item-head:hover,
.site-item-head:focus-visible {
  outline: none;
  background: hsl(var(--accent));
}

.site-item.is-expanded .site-item-head {
  border-bottom: 1px solid hsl(var(--border));
  border-radius: 10px 10px 0 0;
}

.site-item-chevron {
  flex: none;
  color: hsl(var(--muted-foreground));
  transition: transform 0.2s;
}

.site-item.is-expanded .site-item-chevron {
  transform: rotate(90deg);
}

.site-item-index {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--muted));
  border-radius: 6px;
}

.site-item-name {
  flex: none;
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  font-weight: 500;
  white-space: nowrap;
}

.site-item-name.is-empty {
  font-weight: 400;
  color: hsl(var(--muted-foreground));
}

.site-item-description {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
  white-space: nowrap;
}

.site-item-body {
  padding: 14px 14px 2px;
}

.site-item-body :deep(.ant-form-item) {
  margin-bottom: 12px;
}
</style>
