<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { openWindow } from '@vben/utils';

import { getCmsSiteApi, saveCmsSiteSectionApi } from '#/api/cms/site';
import BusinessDataView from '#/components/business-data-view.vue';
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
  openWindow('/');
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
  <BusinessDataView :description="$t('cms.site.description')" fill :title="$t('cms.site.title')">
    <template #extra>
      <a-button @click="previewSite">
        <template #icon><IconifyIcon class="mr-1" icon="lucide:external-link" /></template>
        {{ $t('cms.site.previewSite') }}
      </a-button>
    </template>
    <a-spin :spinning="loading">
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
          <AppearancePanel :can-edit="canEdit" :template="settings.template" />
        </a-tab-pane>
        <a-tab-pane key="seo" :tab="$t('cms.site.seo')">
          <SeoPanel :can-edit="canEdit" :seo="settings.seo" />
        </a-tab-pane>
      </a-tabs>
    </a-spin>
    <SectionEditor v-model:open="editorOpen" :section="editing" @saved="load" />
  </BusinessDataView>
</template>
