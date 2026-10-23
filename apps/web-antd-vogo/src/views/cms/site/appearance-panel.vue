<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

import { computed, reactive, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import { saveCmsSiteAppearanceApi } from '#/api/cms/site';
import { $t } from '#/locales';

import { SITE_TEMPLATES, TEMPLATE_BRAND_COLORS } from './section-schema';
import TemplateThumb from './template-thumb.vue';

defineOptions({ name: 'CmsSiteAppearancePanel' });

const props = defineProps<{
  brandColor: string;
  canEdit: boolean;
  template: CmsSiteApi.SiteTemplate;
}>();

const BRAND_COLOR_PATTERN = /^#[0-9a-f]{6}$/i;
const BRAND_PRESETS = ['#1d4ed8', '#0f766e', '#6d28d9', '#db2777', '#ea580c', '#0f172a'];

const form = reactive<CmsSiteApi.AppearanceParams>({ brandColor: '', template: 'clean' });
const saving = ref(false);
const customColor = computed(() => form.brandColor.trim());
const colorValid = computed(
  () => !customColor.value || BRAND_COLOR_PATTERN.test(customColor.value),
);
const pickerColor = computed(() =>
  colorValid.value && customColor.value ? customColor.value : TEMPLATE_BRAND_COLORS[form.template],
);

watch(
  () => [props.brandColor, props.template] as const,
  ([brandColor, template]) => Object.assign(form, { brandColor, template }),
  { immediate: true },
);

function thumbColor(template: CmsSiteApi.SiteTemplate) {
  return colorValid.value && customColor.value
    ? customColor.value
    : TEMPLATE_BRAND_COLORS[template];
}

function selectTemplate(template: CmsSiteApi.SiteTemplate) {
  if (props.canEdit) form.template = template;
}

function setColor(color: string) {
  if (props.canEdit) form.brandColor = color;
}

function preview(template: CmsSiteApi.SiteTemplate) {
  window.open(`/?template=${template}`, '_blank', 'noopener');
}

async function save() {
  if (!colorValid.value) {
    message.error($t('cms.site.brandColorInvalid'));
    return;
  }
  saving.value = true;
  try {
    await saveCmsSiteAppearanceApi({ brandColor: customColor.value, template: form.template });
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
      :aria-checked="form.template === option"
      class="site-template"
      :class="[{ 'is-active': form.template === option, 'is-readonly': !canEdit }]"
      :data-template="option"
      role="radio"
      tabindex="0"
      @click="selectTemplate(option)"
      @keydown.enter.prevent="selectTemplate(option)"
      @keydown.space.prevent="selectTemplate(option)"
    >
      <TemplateThumb :color="thumbColor(option)" :template="option" />
      <div class="site-template-body">
        <div class="flex items-center justify-between gap-2">
          <span class="font-medium">{{ $t(`cms.site.templates.${option}.name`) }}</span>
          <span v-if="form.template === option" class="site-template-check">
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

  <h4 class="mb-3 mt-6 text-sm font-medium">{{ $t('cms.site.brandColor') }}</h4>
  <div class="site-color-row">
    <label class="site-color-picker" :style="{ background: pickerColor }">
      <input
        :aria-label="$t('cms.site.brandColor')"
        :disabled="!canEdit"
        type="color"
        :value="pickerColor"
        @input="setColor(($event.target as HTMLInputElement).value)"
      />
    </label>
    <a-input
      v-model:value="form.brandColor"
      allow-clear
      class="site-color-input"
      :disabled="!canEdit"
      :placeholder="TEMPLATE_BRAND_COLORS[form.template]"
      :status="colorValid ? '' : 'error'"
    />
    <span class="ml-2 text-xs text-muted-foreground">{{ $t('cms.site.brandPresets') }}</span>
    <button
      v-for="color in BRAND_PRESETS"
      :key="color"
      :aria-label="color"
      class="site-color-preset"
      :class="[{ 'is-active': customColor.toLowerCase() === color }]"
      :data-brand-preset="color"
      :disabled="!canEdit"
      :style="{ background: color }"
      type="button"
      @click="setColor(color)"
    ></button>
    <a-button v-if="canEdit && customColor" size="small" type="link" @click="form.brandColor = ''">
      {{ $t('cms.site.useDefaultColor') }}
    </a-button>
  </div>
  <div class="mt-1 text-xs" :class="colorValid ? 'text-muted-foreground' : 'text-destructive'">
    {{ colorValid ? $t('cms.site.brandColorHint') : $t('cms.site.brandColorInvalid') }}
  </div>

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

.site-color-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.site-color-picker {
  position: relative;
  flex: none;
  width: 32px;
  height: 32px;
  overflow: hidden;
  cursor: pointer;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.site-color-picker input {
  position: absolute;
  inset: 0;
  cursor: inherit;
  opacity: 0;
}

.site-color-input {
  width: 160px;
}

.site-color-preset {
  width: 22px;
  height: 22px;
  cursor: pointer;
  border: 2px solid hsl(var(--background));
  border-radius: 999px;
  box-shadow: 0 0 0 1px hsl(var(--border));
}

.site-color-preset.is-active {
  box-shadow: 0 0 0 2px hsl(var(--primary));
}

.site-color-preset:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}
</style>
