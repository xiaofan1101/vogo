<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { getCmsSiteApi, saveCmsSiteSectionApi } from '#/api/cms/site';
import { $t } from '#/locales';

import AppearancePanel from './appearance-panel.vue';
import SectionEditor from './section-editor.vue';
import SectionsPanel from './sections-panel.vue';
import SeoPanel from './seo-panel.vue';

defineOptions({ name: 'CmsSite' });

type SiteTab = 'appearance' | 'sections' | 'seo';

const { hasAccessByCodes } = useAccess();
const canEdit = computed(() => hasAccessByCodes(['cms:site:edit']));
const loading = ref(false);
const activeTab = ref<SiteTab>('sections');
const settings = ref<CmsSiteApi.SiteSettings>({
  brandColor: '',
  sections: [],
  seo: { seoDescription: '', seoKeywords: '', seoTitle: '' },
  template: 'clean',
});
const editorOpen = ref(false);
const editing = ref<CmsSiteApi.Section>();

async function load() {
  loading.value = true;
  try {
    settings.value = await getCmsSiteApi();
  } finally {
    loading.value = false;
  }
}

function previewSite() {
  window.open('/', '_blank', 'noopener');
}

async function toggleSection(section: CmsSiteApi.Section, enabled: boolean) {
  const { configured: _configured, visible: _visible, ...params } = section;
  await saveCmsSiteSectionApi({ ...params, status: enabled ? 1 : 2 });
  await load();
}

function editSection(section: CmsSiteApi.Section) {
  editing.value = section;
  editorOpen.value = true;
}

onMounted(load);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <div class="text-lg font-medium">{{ $t('cms.site.title') }}</div>
        <div class="mt-1 text-sm text-muted-foreground">{{ $t('cms.site.description') }}</div>
      </div>
      <a-button @click="previewSite">
        <template #icon><IconifyIcon class="mr-1" icon="lucide:external-link" /></template>
        {{ $t('cms.site.previewSite') }}
      </a-button>
    </div>
    <a-spin :spinning="loading">
      <a-card>
        <a-tabs v-model:active-key="activeTab">
          <a-tab-pane key="sections" :tab="$t('cms.site.sections')">
            <SectionsPanel
              :can-edit="canEdit"
              :sections="settings.sections"
              @edit="editSection"
              @toggle="toggleSection"
            />
          </a-tab-pane>
          <a-tab-pane key="appearance" :tab="$t('cms.site.appearance')">
            <AppearancePanel
              :brand-color="settings.brandColor"
              :can-edit="canEdit"
              :template="settings.template"
            />
          </a-tab-pane>
          <a-tab-pane key="seo" :tab="$t('cms.site.seo')">
            <SeoPanel :can-edit="canEdit" :seo="settings.seo" />
          </a-tab-pane>
        </a-tabs>
      </a-card>
    </a-spin>
    <SectionEditor v-model:open="editorOpen" :section="editing" @saved="load" />
  </div>
</template>
