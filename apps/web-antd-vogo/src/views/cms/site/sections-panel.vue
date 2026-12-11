<script lang="ts" setup>
import type { SectionState } from './section-schema';

import type { CmsSiteApi } from '#/api/cms/site';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

import { isAlwaysShown, sectionItemCount, sectionState } from './section-schema';

defineOptions({ name: 'CmsSiteSectionsPanel' });

defineProps<{ canEdit: boolean; sections: CmsSiteApi.Section[] }>();
const emit = defineEmits<{
  edit: [section: CmsSiteApi.Section];
  toggle: [section: CmsSiteApi.Section, enabled: boolean];
}>();

const STATE_COLORS: Record<SectionState, string> = {
  disabled: 'default',
  empty: 'orange',
  fallback: 'blue',
  visible: 'green',
};

function summary(section: CmsSiteApi.Section) {
  if (!section.configured) return '';
  const title = (section.code === 'footer' ? section.content : section.title).trim();
  const count = sectionItemCount(section);
  const countText =
    count === undefined ? '' : $t(`cms.site.countLabels.${section.code}`, { count });
  return [title, countText].filter(Boolean).join(' · ');
}

function isLive(section: CmsSiteApi.Section) {
  const state = sectionState(section);
  return state === 'fallback' || state === 'visible';
}
</script>

<template>
  <p class="mb-4 text-sm text-muted-foreground">{{ $t('cms.site.sectionsHint') }}</p>
  <ol class="site-sections">
    <li
      v-for="(section, index) in sections"
      :key="section.code"
      class="site-section"
      :class="[{ 'is-live': isLive(section) }]"
      :data-section-row="section.code"
    >
      <span class="site-section-order">{{ String(index + 1).padStart(2, '0') }}</span>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-medium">{{ $t(`cms.site.sectionNames.${section.code}`) }}</span>
          <a-tag :bordered="false" :color="STATE_COLORS[sectionState(section)]">
            {{ $t(`cms.site.state.${sectionState(section)}`) }}
          </a-tag>
        </div>
        <div class="mt-1 text-xs text-muted-foreground">
          {{ $t(`cms.site.sectionDescriptions.${section.code}`) }}
        </div>
        <div class="site-section-summary" :class="[{ 'is-empty': !summary(section) }]">
          {{ summary(section) || $t('cms.site.emptySummary') }}
        </div>
      </div>
      <div class="site-section-actions">
        <span v-if="isAlwaysShown(section.code)" class="text-xs text-muted-foreground">
          {{ $t('cms.site.alwaysShown') }}
        </span>
        <a-switch
          v-else-if="section.configured"
          :checked="section.status === 1"
          :checked-children="$t('cms.site.show')"
          :disabled="!canEdit"
          :un-checked-children="$t('cms.site.hide')"
          @change="
            (checked: boolean | number | string) => emit('toggle', section, checked === true)
          "
        />
        <a-button
          v-if="canEdit"
          :type="section.configured ? 'default' : 'primary'"
          :ghost="!section.configured"
          size="small"
          @click="emit('edit', section)"
        >
          <template #icon><IconifyIcon class="me-1" icon="lucide:pencil" /></template>
          {{ section.configured ? $t('cms.site.edit') : $t('cms.site.fill') }}
        </a-button>
      </div>
    </li>
  </ol>
</template>

<style scoped>
.site-sections {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 0;
  margin: 0;
  list-style: none;
}

.site-section {
  display: flex;
  flex-wrap: wrap;
  gap: 12px 16px;
  align-items: center;
  padding: 12px 16px;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  transition: border-color 0.2s;
}

.site-section:hover {
  border-color: hsl(var(--primary) / 50%);
}

.site-section-order {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  font-size: 12px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--muted));
  border-radius: 8px;
}

.site-section.is-live .site-section-order {
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 12%);
}

.site-section-summary {
  margin-top: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 13px;
  white-space: nowrap;
}

.site-section-summary.is-empty {
  color: hsl(var(--muted-foreground));
}

.site-section-actions {
  display: flex;
  flex: none;
  gap: 12px;
  align-items: center;
  margin-inline-start: auto;
}
</style>
