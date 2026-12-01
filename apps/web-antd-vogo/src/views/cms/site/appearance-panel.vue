<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

import { ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';
import { openWindow } from '@vben/utils';

import { message } from 'ant-design-vue';

import { saveCmsSiteAppearanceApi } from '#/api/cms/site';
import { $t } from '#/locales';

import { SITE_TEMPLATES, TEMPLATE_BRAND_COLORS } from './section-schema';
import TemplateThumb from './template-thumb.vue';

defineOptions({ name: 'CmsSiteAppearancePanel' });

const props = defineProps<{
  canEdit: boolean;
  template: CmsSiteApi.SiteTemplate;
}>();

const selected = ref<CmsSiteApi.SiteTemplate>('clean');
const saving = ref(false);

watch(
  () => props.template,
  (value) => (selected.value = value),
  { immediate: true },
);

function selectTemplate(option: CmsSiteApi.SiteTemplate) {
  if (props.canEdit) selected.value = option;
}

function preview(option: CmsSiteApi.SiteTemplate) {
  openWindow(`/?template=${option}`);
}

async function save() {
  saving.value = true;
  try {
    await saveCmsSiteAppearanceApi({ template: selected.value });
    message.success($t('cms.site.saved'));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <p class="mb-4 text-sm text-muted-foreground">{{ $t('cms.site.appearanceHint') }}</p>
  <h4 class="mb-3 text-sm font-medium">{{ $t('cms.site.template') }}</h4>
  <div class="site-templates" role="radiogroup">
    <div
      v-for="option in SITE_TEMPLATES"
      :key="option"
      :aria-checked="selected === option"
      class="site-template"
      :class="[{ 'is-active': selected === option, 'is-readonly': !canEdit }]"
      :data-template="option"
      role="radio"
      tabindex="0"
      @click="selectTemplate(option)"
      @keydown.enter.prevent="selectTemplate(option)"
      @keydown.space.prevent="selectTemplate(option)"
    >
      <TemplateThumb :color="TEMPLATE_BRAND_COLORS[option]" :template="option" />
      <div class="site-template-body">
        <div class="flex items-center justify-between gap-2">
          <span class="font-medium">{{ $t(`cms.site.templates.${option}.name`) }}</span>
          <span v-if="selected === option" class="site-template-check">
            <IconifyIcon icon="lucide:check" />
          </span>
        </div>
        <div class="text-xs text-muted-foreground">
          {{ $t(`cms.site.templates.${option}.description`) }}
        </div>
        <a-button class="self-start !px-0" size="small" type="link" @click.stop="preview(option)">
          {{ $t('cms.site.preview') }}
          <IconifyIcon class="ml-1" icon="lucide:external-link" />
        </a-button>
      </div>
    </div>
  </div>

  <p class="mt-4 text-xs text-muted-foreground">{{ $t('cms.site.brandColorMoved') }}</p>

  <div v-if="canEdit" class="mt-6 border-t border-border pt-4">
    <a-button data-action="save-appearance" :loading="saving" type="primary" @click="save">
      {{ $t('cms.site.saveAppearance') }}
    </a-button>
  </div>
</template>

<style scoped>
.site-templates {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 16px;
}

.site-template {
  overflow: hidden;
  cursor: pointer;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  transition:
    border-color 0.2s,
    box-shadow 0.2s;
}

.site-template:hover,
.site-template:focus-visible {
  outline: none;
  border-color: hsl(var(--primary));
}

.site-template.is-active {
  border-color: hsl(var(--primary));
  box-shadow: 0 0 0 1px hsl(var(--primary));
}

.site-template.is-readonly {
  cursor: default;
}

.site-template :deep(.thumb) {
  border-width: 0 0 1px;
  border-radius: 0;
}

.site-template-body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px 6px;
}

.site-template-check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  font-size: 12px;
  color: hsl(var(--primary-foreground));
  background: hsl(var(--primary));
  border-radius: 999px;
}
</style>
