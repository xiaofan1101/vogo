<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

import { reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { saveCmsSiteSeoApi } from '#/api/cms/site';
import { $t } from '#/locales';

defineOptions({ name: 'CmsSiteSeoPanel' });

const props = defineProps<{ canEdit: boolean; seo: CmsSiteApi.Seo }>();

const form = reactive<CmsSiteApi.SeoParams>({ seoDescription: '', seoKeywords: '', seoTitle: '' });
const saving = ref(false);
const siteHost = window.location.host;

watch(
  () => props.seo,
  (seo) => Object.assign(form, seo),
  { immediate: true },
);

async function save() {
  saving.value = true;
  try {
    await saveCmsSiteSeoApi({ ...form });
    message.success($t('cms.site.saved'));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <p class="mb-4 text-sm text-muted-foreground">{{ $t('cms.site.seoHint') }}</p>
  <div class="site-seo">
    <a-form :disabled="!canEdit" layout="vertical">
      <a-form-item :extra="$t('cms.site.seoTitleHint')" :label="$t('cms.site.seoTitle')">
        <a-input v-model:value="form.seoTitle" :maxlength="200" show-count />
      </a-form-item>
      <a-form-item :extra="$t('cms.site.seoKeywordsHint')" :label="$t('cms.site.seoKeywords')">
        <a-input v-model:value="form.seoKeywords" :maxlength="255" />
      </a-form-item>
      <a-form-item
        :extra="$t('cms.site.seoDescriptionHint')"
        :label="$t('cms.site.seoDescription')"
      >
        <a-textarea v-model:value="form.seoDescription" :maxlength="500" :rows="4" show-count />
      </a-form-item>
      <div v-if="canEdit" class="border-t border-border pt-4">
        <a-button data-action="save-seo" :loading="saving" type="primary" @click="save">
          {{ $t('cms.site.saveSeo') }}
        </a-button>
      </div>
    </a-form>
    <div data-seo-preview>
      <h4 class="mb-3 text-sm font-medium">{{ $t('cms.site.seoPreview') }}</h4>
      <div class="site-serp">
        <div class="text-xs text-muted-foreground">{{ siteHost }}</div>
        <div class="site-serp-title" :class="[{ 'is-empty': !form.seoTitle.trim() }]">
          {{ form.seoTitle.trim() || $t('cms.site.seoPreviewTitle') }}
        </div>
        <div class="site-serp-description">
          {{ form.seoDescription.trim() || $t('cms.site.seoPreviewDescription') }}
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.site-seo {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 420px);
  gap: 32px;
  align-items: start;
}

@media (max-width: 1024px) {
  .site-seo {
    grid-template-columns: minmax(0, 1fr);
  }
}

.site-serp {
  padding: 16px;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
}

.site-serp-title {
  margin: 4px 0;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 18px;
  line-height: 1.4;
  color: hsl(var(--primary));
  white-space: nowrap;
}

.site-serp-title.is-empty {
  color: hsl(var(--muted-foreground));
}

.site-serp-description {
  display: -webkit-box;
  overflow: hidden;
  -webkit-line-clamp: 2;
  font-size: 13px;
  line-height: 1.6;
  color: hsl(var(--muted-foreground));
  -webkit-box-orient: vertical;
}
</style>
