<script lang="ts" setup>
import type { SectionDraft } from './section-schema';

import type { CmsSiteApi } from '#/api/cms/site';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { saveCmsSiteSectionApi } from '#/api/cms/site';
import { $t } from '#/locales';

import ActionFields from './action-fields.vue';
import { fromDraft, SITE_ICONS, toDraft } from './section-schema';

defineOptions({ name: 'CmsSiteSectionEditor' });

const props = defineProps<{ section?: CmsSiteApi.Section }>();
const emit = defineEmits<{ saved: [] }>();
const open = defineModel<boolean>('open', { required: true });

const saving = ref(false);
const draft = ref<SectionDraft>();
const code = computed(() => props.section?.code ?? '');
const iconOptions = SITE_ICONS.map((icon) => ({ label: icon, value: icon }));
const showTitle = computed(() => code.value !== 'footer');
const showSubtitle = computed(() =>
  ['cases', 'cta', 'features', 'hero', 'pricing'].includes(code.value),
);

watch(
  () => [open.value, props.section] as const,
  ([isOpen, section]) => {
    if (isOpen && section) draft.value = toDraft(section);
  },
  { immediate: true },
);

function removeAt<T>(list: T[], index: number) {
  list.splice(index, 1);
}

function moveAt<T>(list: T[], index: number, delta: number) {
  const target = index + delta;
  if (target < 0 || target >= list.length) return;
  const [item] = list.splice(index, 1);
  list.splice(target, 0, item as T);
}

async function save() {
  if (!draft.value || !code.value) return;
  saving.value = true;
  try {
    await saveCmsSiteSectionApi(fromDraft(code.value, draft.value));
    message.success($t('cms.site.saved'));
    open.value = false;
    emit('saved');
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :confirm-loading="saving"
    :ok-text="$t('cms.site.save')"
    :title="code ? $t(`cms.site.sectionNames.${code}`) : ''"
    width="760px"
    @ok="save"
  >
    <a-form v-if="draft" layout="vertical">
      <a-form-item v-if="showTitle" :label="$t('cms.site.fields.title')">
        <a-input v-model:value="draft.title" :maxlength="80" />
      </a-form-item>
      <a-form-item v-if="showSubtitle" :label="$t('cms.site.fields.subtitle')">
        <a-textarea v-model:value="draft.subtitle" :maxlength="200" :rows="2" />
      </a-form-item>
      <a-form-item v-if="code === 'announcement'" :label="$t('cms.site.fields.linkUrl')">
        <a-input v-model:value="draft.linkUrl" :maxlength="512" />
      </a-form-item>

      <template v-if="code === 'hero'">
        <a-form-item :extra="$t('cms.site.fields.imageHint')" :label="$t('cms.site.fields.image')">
          <a-input v-model:value="draft.image" :maxlength="512" />
        </a-form-item>
        <a-form-item :label="$t('cms.site.fields.badge')">
          <a-input v-model:value="draft.badge" :maxlength="30" />
        </a-form-item>
        <a-form-item :label="$t('cms.site.fields.highlights')">
          <a-textarea v-model:value="draft.highlights" :rows="3" />
        </a-form-item>
      </template>
      <template v-if="code === 'hero' || code === 'cta'">
        <ActionFields v-model="draft.primaryAction" :label="$t('cms.site.fields.primaryAction')" />
        <ActionFields
          v-model="draft.secondaryAction"
          :label="$t('cms.site.fields.secondaryAction')"
        />
      </template>

      <template v-if="code === 'features'">
        <div v-for="(item, index) in draft.features" :key="index" class="site-editor-item">
          <div class="flex gap-2">
            <a-select v-model:value="item.icon" class="w-40" :options="iconOptions" />
            <a-input
              v-model:value="item.title"
              :maxlength="80"
              :placeholder="$t('cms.site.fields.title')"
            />
          </div>
          <a-input
            v-model:value="item.description"
            :maxlength="120"
            :placeholder="$t('cms.site.fields.description')"
          />
          <a-textarea
            v-model:value="item.points"
            :placeholder="$t('cms.site.fields.points')"
            :rows="3"
          />
          <div class="site-editor-actions">
            <a-button size="small" @click="moveAt(draft.features, index, -1)">
              {{ $t('cms.site.moveUp') }}
            </a-button>
            <a-button size="small" @click="moveAt(draft.features, index, 1)">
              {{ $t('cms.site.moveDown') }}
            </a-button>
            <a-button danger size="small" @click="removeAt(draft.features, index)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
        </div>
        <a-button
          block
          type="dashed"
          @click="draft.features.push({ description: '', icon: 'layers', points: '', title: '' })"
        >
          {{ $t('cms.site.add') }}
        </a-button>
      </template>

      <template v-if="code === 'showcase'">
        <div v-for="(item, index) in draft.showcase" :key="index" class="site-editor-item">
          <div class="flex gap-2">
            <a-input
              v-model:value="item.kicker"
              class="w-40"
              :maxlength="20"
              :placeholder="$t('cms.site.fields.kicker')"
            />
            <a-input
              v-model:value="item.title"
              :maxlength="80"
              :placeholder="$t('cms.site.fields.title')"
            />
          </div>
          <a-textarea
            v-model:value="item.description"
            :maxlength="300"
            :placeholder="$t('cms.site.fields.description')"
            :rows="2"
          />
          <a-input
            v-model:value="item.image"
            :maxlength="512"
            :placeholder="$t('cms.site.fields.image')"
          />
          <div v-for="(point, pointIndex) in item.points" :key="pointIndex" class="flex gap-2">
            <a-input v-model:value="point.title" :placeholder="$t('cms.site.fields.pointTitle')" />
            <a-input v-model:value="point.text" :placeholder="$t('cms.site.fields.pointText')" />
            <a-button danger size="small" @click="removeAt(item.points, pointIndex)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
          <a-button size="small" type="dashed" @click="item.points.push({ text: '', title: '' })">
            {{ $t('cms.site.add') }}{{ $t('cms.site.fields.pointTitle') }}
          </a-button>
          <ActionFields v-model="item.link" :label="$t('cms.site.fields.linkText')" />
          <div class="site-editor-actions">
            <a-button size="small" @click="moveAt(draft.showcase, index, -1)">
              {{ $t('cms.site.moveUp') }}
            </a-button>
            <a-button size="small" @click="moveAt(draft.showcase, index, 1)">
              {{ $t('cms.site.moveDown') }}
            </a-button>
            <a-button danger size="small" @click="removeAt(draft.showcase, index)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
        </div>
        <a-button
          block
          type="dashed"
          @click="
            draft.showcase.push({
              description: '',
              image: '',
              kicker: '',
              link: { text: '', url: '' },
              points: [],
              title: '',
            })
          "
        >
          {{ $t('cms.site.add') }}
        </a-button>
      </template>

      <template v-if="code === 'pricing'">
        <a-form-item :label="$t('cms.site.fields.plans')">
          <div v-for="(plan, index) in draft.plans" :key="index" class="mb-2 flex gap-2">
            <a-input
              v-model:value="plan.name"
              :maxlength="20"
              :placeholder="$t('cms.site.fields.planName')"
            />
            <a-input
              v-model:value="plan.note"
              :maxlength="60"
              :placeholder="$t('cms.site.fields.planNote')"
            />
            <a-checkbox v-model:checked="plan.highlighted">
              {{ $t('cms.site.fields.highlighted') }}
            </a-checkbox>
            <a-button danger size="small" @click="removeAt(draft.plans, index)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
          <a-button
            v-if="draft.plans.length < 4"
            size="small"
            type="dashed"
            @click="draft.plans.push({ highlighted: false, name: '', note: '' })"
          >
            {{ $t('cms.site.add') }}
          </a-button>
        </a-form-item>
        <a-form-item :extra="$t('cms.site.fields.valueHint')" :label="$t('cms.site.fields.rows')">
          <div v-for="(row, index) in draft.rows" :key="index" class="mb-2 flex gap-2">
            <a-input
              v-model:value="row.label"
              :maxlength="60"
              :placeholder="$t('cms.site.fields.rowLabel')"
            />
            <a-input
              v-for="(plan, planIndex) in draft.plans"
              :key="planIndex"
              v-model:value="row.values[planIndex]"
              :maxlength="40"
              :placeholder="plan.name"
            />
            <a-button danger size="small" @click="removeAt(draft.rows, index)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
          <a-button
            size="small"
            type="dashed"
            @click="draft.rows.push({ label: '', values: draft.plans.map(() => 'yes') })"
          >
            {{ $t('cms.site.add') }}
          </a-button>
        </a-form-item>
      </template>

      <template v-if="code === 'cases'">
        <div v-for="(item, index) in draft.cases" :key="index" class="site-editor-item">
          <div class="flex gap-2">
            <a-input
              v-model:value="item.name"
              :maxlength="60"
              :placeholder="$t('cms.site.fields.name')"
            />
            <a-input
              v-model:value="item.logo"
              :maxlength="512"
              :placeholder="$t('cms.site.fields.logo')"
            />
          </div>
          <a-textarea
            v-model:value="item.summary"
            :maxlength="200"
            :placeholder="$t('cms.site.fields.summary')"
            :rows="2"
          />
          <div class="site-editor-actions">
            <a-button danger size="small" @click="removeAt(draft.cases, index)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
        </div>
        <a-button
          block
          type="dashed"
          @click="draft.cases.push({ logo: '', name: '', summary: '' })"
        >
          {{ $t('cms.site.add') }}
        </a-button>
      </template>

      <template v-if="code === 'footer'">
        <a-form-item :label="$t('cms.site.fields.content')">
          <a-textarea v-model:value="draft.content" :maxlength="1000" :rows="2" />
        </a-form-item>
        <div v-for="(column, index) in draft.columns" :key="index" class="site-editor-item">
          <a-input
            v-model:value="column.title"
            :maxlength="20"
            :placeholder="$t('cms.site.fields.columnTitle')"
          />
          <a-textarea
            v-model:value="column.links"
            :placeholder="$t('cms.site.fields.links')"
            :rows="3"
          />
          <div class="site-editor-actions">
            <a-button danger size="small" @click="removeAt(draft.columns, index)">
              {{ $t('cms.site.remove') }}
            </a-button>
          </div>
        </div>
        <a-button
          v-if="draft.columns.length < 4"
          block
          class="mb-4"
          type="dashed"
          @click="draft.columns.push({ links: '', title: '' })"
        >
          {{ $t('cms.site.add') }}{{ $t('cms.site.fields.columns') }}
        </a-button>
        <a-form-item :label="$t('cms.site.fields.icp')">
          <a-input v-model:value="draft.icp" :maxlength="40" />
        </a-form-item>
      </template>
    </a-form>
  </a-modal>
</template>

<style scoped>
.site-editor-item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  margin-bottom: 12px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.site-editor-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}
</style>
