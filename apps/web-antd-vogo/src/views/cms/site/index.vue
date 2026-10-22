<script lang="ts" setup>
import type { CmsSiteApi } from '#/api/cms/site';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  getCmsSiteApi,
  saveCmsSiteAppearanceApi,
  saveCmsSiteSectionApi,
  saveCmsSiteSeoApi,
} from '#/api/cms/site';
import { $t } from '#/locales';

import SectionEditor from './section-editor.vue';
import { sectionState, SITE_TEMPLATES } from './section-schema';

defineOptions({ name: 'CmsSite' });

const BRAND_COLOR_PATTERN = /^#[0-9a-f]{6}$/i;
const STATE_COLORS = { disabled: 'default', empty: 'orange', fallback: 'blue', visible: 'green' };

const { hasAccessByCodes } = useAccess();
const canEdit = computed(() => hasAccessByCodes(['cms:site:edit']));
const loading = ref(false);
const savingAppearance = ref(false);
const savingSeo = ref(false);
const appearance = reactive<CmsSiteApi.AppearanceParams>({ brandColor: '', template: 'clean' });
const seo = reactive<CmsSiteApi.SeoParams>({ seoDescription: '', seoKeywords: '', seoTitle: '' });
const sections = ref<CmsSiteApi.Section[]>([]);
type SiteTab = 'appearance' | 'sections' | 'seo';

const activeTab = ref<SiteTab>('sections');
const editorOpen = ref(false);
const editing = ref<CmsSiteApi.Section>();
const brandColorValid = computed(
  () => !appearance.brandColor.trim() || BRAND_COLOR_PATTERN.test(appearance.brandColor.trim()),
);

async function load() {
  loading.value = true;
  try {
    const data = await getCmsSiteApi();
    Object.assign(appearance, { brandColor: data.brandColor, template: data.template });
    Object.assign(seo, data.seo);
    sections.value = data.sections;
  } finally {
    loading.value = false;
  }
}

function selectTemplate(template: CmsSiteApi.SiteTemplate) {
  if (canEdit.value) appearance.template = template;
}

function openPreview(path: string) {
  window.open(path, '_blank', 'noopener');
}

async function saveAppearance() {
  if (!brandColorValid.value) {
    message.error($t('cms.site.brandColorInvalid'));
    return;
  }
  savingAppearance.value = true;
  try {
    await saveCmsSiteAppearanceApi({
      brandColor: appearance.brandColor.trim(),
      template: appearance.template,
    });
    message.success($t('cms.site.saved'));
  } finally {
    savingAppearance.value = false;
  }
}

async function saveSeo() {
  savingSeo.value = true;
  try {
    await saveCmsSiteSeoApi({ ...seo });
    message.success($t('cms.site.saved'));
  } finally {
    savingSeo.value = false;
  }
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
    <div class="mb-4 flex items-center justify-between">
      <div class="text-lg font-medium">{{ $t('cms.site.title') }}</div>
      <a-button @click="openPreview('/')">{{ $t('cms.site.previewSite') }}</a-button>
    </div>
    <a-spin :spinning="loading">
      <a-card>
        <a-tabs v-model:active-key="activeTab">
          <a-tab-pane key="sections" :tab="$t('cms.site.sections')">
            <p class="mb-3 text-sm opacity-70">{{ $t('cms.site.sectionsHint') }}</p>
            <div
              v-for="section in sections"
              :key="section.code"
              class="site-section-row"
              :data-section-row="section.code"
            >
              <span class="font-medium">{{ $t(`cms.site.sectionNames.${section.code}`) }}</span>
              <a-tag :color="STATE_COLORS[sectionState(section)]">
                {{ $t(`cms.site.state.${sectionState(section)}`) }}
              </a-tag>
              <span class="ml-auto flex items-center gap-3">
                <a-switch
                  :checked="section.status === 1"
                  :disabled="!canEdit || !section.configured"
                  size="small"
                  @change="
                    (checked: boolean | number | string) => toggleSection(section, checked === true)
                  "
                />
                <a-button v-if="canEdit" size="small" @click="editSection(section)">
                  {{ $t('cms.site.edit') }}
                </a-button>
              </span>
            </div>
          </a-tab-pane>
          <a-tab-pane key="appearance" :tab="$t('cms.site.appearance')">
            <p class="mb-3 text-sm opacity-70">{{ $t('cms.site.appearanceHint') }}</p>
            <div class="site-templates">
              <div
                v-for="template in SITE_TEMPLATES"
                :key="template"
                class="site-template"
                :class="[{ 'is-active': appearance.template === template }]"
                :data-template="template"
                role="button"
                tabindex="0"
                @click="selectTemplate(template)"
                @keydown.enter="selectTemplate(template)"
              >
                <div class="site-template-thumb" :class="[`thumb-${template}`]"></div>
                <div class="font-medium">{{ $t(`cms.site.templates.${template}.name`) }}</div>
                <div class="text-xs opacity-70">
                  {{ $t(`cms.site.templates.${template}.description`) }}
                </div>
                <a-button
                  size="small"
                  type="link"
                  @click.stop="openPreview(`/?template=${template}`)"
                >
                  {{ $t('cms.site.preview') }}
                </a-button>
              </div>
            </div>
            <a-form class="mt-4 max-w-xl" :disabled="!canEdit" layout="vertical">
              <a-form-item
                :help="
                  brandColorValid ? $t('cms.site.brandColorHint') : $t('cms.site.brandColorInvalid')
                "
                :label="$t('cms.site.brandColor')"
                :validate-status="brandColorValid ? '' : 'error'"
              >
                <div class="flex items-center gap-2">
                  <a-input
                    v-model:value="appearance.brandColor"
                    allow-clear
                    placeholder="#1d4ed8"
                  />
                  <span
                    class="site-color-swatch"
                    :style="{ background: brandColorValid ? appearance.brandColor : 'transparent' }"
                  ></span>
                </div>
              </a-form-item>
              <a-button
                v-if="canEdit"
                data-action="save-appearance"
                :loading="savingAppearance"
                type="primary"
                @click="saveAppearance"
              >
                {{ $t('cms.site.saveAppearance') }}
              </a-button>
            </a-form>
          </a-tab-pane>
          <a-tab-pane key="seo" :tab="$t('cms.site.seo')">
            <a-form class="max-w-xl" :disabled="!canEdit" layout="vertical">
              <a-form-item :label="$t('cms.site.seoTitle')">
                <a-input v-model:value="seo.seoTitle" :maxlength="200" />
              </a-form-item>
              <a-form-item :label="$t('cms.site.seoKeywords')">
                <a-input v-model:value="seo.seoKeywords" :maxlength="255" />
              </a-form-item>
              <a-form-item :label="$t('cms.site.seoDescription')">
                <a-textarea v-model:value="seo.seoDescription" :maxlength="500" :rows="3" />
              </a-form-item>
              <a-button
                v-if="canEdit"
                data-action="save-seo"
                :loading="savingSeo"
                type="primary"
                @click="saveSeo"
              >
                {{ $t('cms.site.saveSeo') }}
              </a-button>
            </a-form>
          </a-tab-pane>
        </a-tabs>
      </a-card>
    </a-spin>
    <SectionEditor v-model:open="editorOpen" :section="editing" @saved="load" />
  </div>
</template>

<style scoped>
.site-templates {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 12px;
}

.site-template {
  padding: 10px;
  cursor: pointer;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
}

.site-template.is-active {
  border: 2px solid hsl(var(--primary));
}

.site-template-thumb {
  height: 72px;
  margin-bottom: 8px;
  border-radius: 6px;
}

.thumb-clean {
  background: linear-gradient(180deg, #fff 45%, #dbeafe);
  border: 1px solid #e2e8f0;
}

.thumb-gradient {
  background: linear-gradient(135deg, #ede9fe, #dbeafe);
}

.thumb-midnight {
  background: radial-gradient(circle at 50% 0, #065f46, #07090d 70%);
}

.site-color-swatch {
  flex: none;
  width: 28px;
  height: 28px;
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
}

.site-section-row {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 10px 0;
  border-bottom: 1px solid hsl(var(--border));
}

.site-section-row:last-child {
  border-bottom: 0;
}
</style>
