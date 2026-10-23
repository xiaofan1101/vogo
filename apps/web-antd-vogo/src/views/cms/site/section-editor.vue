<script lang="ts" setup>
import type { SectionDraft } from './section-schema';

import type { CmsSiteApi } from '#/api/cms/site';

import { computed, h, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import { saveCmsSiteSectionApi } from '#/api/cms/site';
import { $t } from '#/locales';

import ActionFields from './action-fields.vue';
import ImageInput from './image-input.vue';
import ItemCard from './item-card.vue';
import { addPlan, fromDraft, removePlan, SITE_ICONS, toDraft } from './section-schema';

defineOptions({ name: 'CmsSiteSectionEditor' });

const props = defineProps<{ section?: CmsSiteApi.Section }>();
const emit = defineEmits<{ saved: [] }>();
const open = defineModel<boolean>('open', { required: true });

const saving = ref(false);
const draft = ref<SectionDraft>();
/** 当前展开的列表项下标，-1 表示全部收起；每个板块只有一个可折叠列表。 */
const openIndex = ref(-1);
const code = computed(() => props.section?.code ?? '');
const iconOptions = SITE_ICONS.map((icon) => ({
  label: h('span', { class: 'inline-flex items-center gap-2' }, [
    h(IconifyIcon, { icon: `lucide:${icon}` }),
    icon,
  ]),
  value: icon,
}));
const showTitle = computed(() => code.value !== 'footer');
const showSubtitle = computed(() =>
  ['cases', 'cta', 'features', 'hero', 'pricing'].includes(code.value),
);

watch(
  () => [open.value, props.section] as const,
  ([isOpen, section]) => {
    if (isOpen && section) {
      draft.value = toDraft(section);
      openIndex.value = -1;
    }
  },
  { immediate: true },
);

function removeAt<T>(list: T[], index: number) {
  list.splice(index, 1);
}

function toggleItem(index: number) {
  openIndex.value = openIndex.value === index ? -1 : index;
}

function addItem<T>(list: T[], item: T) {
  list.push(item);
  openIndex.value = list.length - 1;
}

function moveItem<T>(list: T[], index: number, delta: number) {
  const target = index + delta;
  if (target < 0 || target >= list.length) return;
  const [item] = list.splice(index, 1);
  list.splice(target, 0, item as T);
  if (openIndex.value === index) openIndex.value = target;
  else if (openIndex.value === target) openIndex.value = index;
}

function removeItem<T>(list: T[], index: number) {
  list.splice(index, 1);
  if (openIndex.value === index) openIndex.value = -1;
  else if (openIndex.value > index) openIndex.value -= 1;
}

/** 页脚栏目摘要：取每行「文字|地址」中的文字。 */
function linkTexts(links: string) {
  return links
    .split('\n')
    .map((line) => line.split('|')[0]?.trim())
    .filter(Boolean)
    .join(' / ');
}

function handleAddPlan() {
  if (draft.value) draft.value = addPlan(draft.value);
}

function handleRemovePlan(index: number) {
  if (draft.value) draft.value = removePlan(draft.value, index);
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
  <a-drawer
    v-model:open="open"
    :title="code ? $t(`cms.site.sectionNames.${code}`) : ''"
    :width="720"
  >
    <p v-if="code" class="mb-4 text-sm text-muted-foreground">
      {{ $t(`cms.site.sectionDescriptions.${code}`) }}
    </p>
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
          <ImageInput v-model="draft.image" />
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
        <div class="mb-2 text-sm font-medium">
          {{ $t('cms.site.fields.items') }}
          <span class="ml-1 text-muted-foreground">{{ draft.features.length }}</span>
        </div>
        <ItemCard
          v-for="(item, index) in draft.features"
          :key="index"
          :description="item.description"
          :expanded="openIndex === index"
          :index="index"
          :name="item.title"
          :total="draft.features.length"
          @move="moveItem(draft.features, index, $event)"
          @remove="removeItem(draft.features, index)"
          @toggle="toggleItem(index)"
        >
          <template #leading>
            <IconifyIcon class="flex-none text-primary" :icon="`lucide:${item.icon}`" />
          </template>
          <div class="site-editor-row">
            <a-form-item class="w-44 flex-none" :label="$t('cms.site.fields.icon')">
              <a-select v-model:value="item.icon" :options="iconOptions" />
            </a-form-item>
            <a-form-item class="flex-1" :label="$t('cms.site.fields.title')">
              <a-input v-model:value="item.title" data-item-title :maxlength="80" />
            </a-form-item>
          </div>
          <a-form-item :label="$t('cms.site.fields.description')">
            <a-input v-model:value="item.description" :maxlength="120" />
          </a-form-item>
          <a-form-item :label="$t('cms.site.fields.points')">
            <a-textarea v-model:value="item.points" :rows="3" />
          </a-form-item>
        </ItemCard>
        <a-button
          block
          type="dashed"
          @click="
            addItem(draft.features, { description: '', icon: 'layers', points: '', title: '' })
          "
        >
          <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
          {{ $t('cms.site.add') }}
        </a-button>
      </template>

      <template v-if="code === 'showcase'">
        <div class="mb-2 text-sm font-medium">
          {{ $t('cms.site.fields.items') }}
          <span class="ml-1 text-muted-foreground">{{ draft.showcase.length }}</span>
        </div>
        <ItemCard
          v-for="(item, index) in draft.showcase"
          :key="index"
          :description="item.description"
          :expanded="openIndex === index"
          :index="index"
          :name="item.title"
          :total="draft.showcase.length"
          @move="moveItem(draft.showcase, index, $event)"
          @remove="removeItem(draft.showcase, index)"
          @toggle="toggleItem(index)"
        >
          <template #leading>
            <a-tag v-if="item.kicker.trim()" class="!m-0 flex-none" :bordered="false" color="blue">
              {{ item.kicker }}
            </a-tag>
          </template>
          <div class="site-editor-row">
            <a-form-item class="w-44 flex-none" :label="$t('cms.site.fields.kicker')">
              <a-input v-model:value="item.kicker" :maxlength="20" />
            </a-form-item>
            <a-form-item class="flex-1" :label="$t('cms.site.fields.title')">
              <a-input v-model:value="item.title" data-item-title :maxlength="80" />
            </a-form-item>
          </div>
          <a-form-item :label="$t('cms.site.fields.description')">
            <a-textarea v-model:value="item.description" :maxlength="300" :rows="2" />
          </a-form-item>
          <a-form-item
            :extra="$t('cms.site.fields.imageHint')"
            :label="$t('cms.site.fields.image')"
          >
            <ImageInput v-model="item.image" />
          </a-form-item>
          <a-form-item :label="$t('cms.site.fields.pointTitle')">
            <div
              v-for="(point, pointIndex) in item.points"
              :key="pointIndex"
              class="mb-2 flex items-center gap-2"
            >
              <a-input
                v-model:value="point.title"
                class="w-44 flex-none"
                :placeholder="$t('cms.site.fields.pointTitle')"
              />
              <a-input v-model:value="point.text" :placeholder="$t('cms.site.fields.pointText')" />
              <a-button
                :aria-label="$t('cms.site.remove')"
                danger
                size="small"
                type="text"
                @click="removeAt(item.points, pointIndex)"
              >
                <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
              </a-button>
            </div>
            <a-button size="small" type="dashed" @click="item.points.push({ text: '', title: '' })">
              <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
              {{ $t('cms.site.add') }}
            </a-button>
          </a-form-item>
          <ActionFields v-model="item.link" :label="$t('cms.site.fields.linkText')" />
        </ItemCard>
        <a-button
          block
          type="dashed"
          @click="
            addItem(draft.showcase, {
              description: '',
              image: '',
              kicker: '',
              link: { text: '', url: '' },
              points: [],
              title: '',
            })
          "
        >
          <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
          {{ $t('cms.site.add') }}
        </a-button>
      </template>

      <template v-if="code === 'pricing'">
        <a-form-item :label="$t('cms.site.fields.plans')">
          <div
            v-for="(plan, index) in draft.plans"
            :key="index"
            class="mb-2 flex items-center gap-2"
          >
            <a-input
              v-model:value="plan.name"
              class="w-44 flex-none"
              :maxlength="20"
              :placeholder="$t('cms.site.fields.planName')"
            />
            <a-input
              v-model:value="plan.note"
              :maxlength="60"
              :placeholder="$t('cms.site.fields.planNote')"
            />
            <a-checkbox v-model:checked="plan.highlighted" class="flex-none">
              {{ $t('cms.site.fields.highlighted') }}
            </a-checkbox>
            <a-button
              :aria-label="$t('cms.site.remove')"
              danger
              size="small"
              type="text"
              @click="handleRemovePlan(index)"
            >
              <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
            </a-button>
          </div>
          <a-button v-if="draft.plans.length < 4" size="small" type="dashed" @click="handleAddPlan">
            <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
            {{ $t('cms.site.add') }}
          </a-button>
        </a-form-item>
        <a-form-item :extra="$t('cms.site.fields.valueHint')" :label="$t('cms.site.fields.rows')">
          <div v-for="(row, index) in draft.rows" :key="index" class="mb-2 flex items-center gap-2">
            <a-input
              v-model:value="row.label"
              class="w-44 flex-none"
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
            <a-button
              :aria-label="$t('cms.site.remove')"
              danger
              size="small"
              type="text"
              @click="removeAt(draft.rows, index)"
            >
              <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
            </a-button>
          </div>
          <a-button
            size="small"
            type="dashed"
            @click="draft.rows.push({ label: '', values: draft.plans.map(() => 'yes') })"
          >
            <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
            {{ $t('cms.site.add') }}
          </a-button>
        </a-form-item>
      </template>

      <template v-if="code === 'cases'">
        <div class="mb-2 text-sm font-medium">
          {{ $t('cms.site.fields.items') }}
          <span class="ml-1 text-muted-foreground">{{ draft.cases.length }}</span>
        </div>
        <ItemCard
          v-for="(item, index) in draft.cases"
          :key="index"
          :description="item.summary"
          :expanded="openIndex === index"
          :index="index"
          :name="item.name"
          :total="draft.cases.length"
          @move="moveItem(draft.cases, index, $event)"
          @remove="removeItem(draft.cases, index)"
          @toggle="toggleItem(index)"
        >
          <a-form-item :label="$t('cms.site.fields.name')">
            <a-input v-model:value="item.name" data-item-title :maxlength="60" />
          </a-form-item>
          <a-form-item :extra="$t('cms.site.fields.imageHint')" :label="$t('cms.site.fields.logo')">
            <ImageInput v-model="item.logo" />
          </a-form-item>
          <a-form-item :label="$t('cms.site.fields.summary')">
            <a-textarea v-model:value="item.summary" :maxlength="200" :rows="2" />
          </a-form-item>
        </ItemCard>
        <a-button
          block
          type="dashed"
          @click="addItem(draft.cases, { logo: '', name: '', summary: '' })"
        >
          <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
          {{ $t('cms.site.add') }}
        </a-button>
      </template>

      <template v-if="code === 'footer'">
        <a-form-item :label="$t('cms.site.fields.content')">
          <a-textarea v-model:value="draft.content" :maxlength="1000" :rows="2" />
        </a-form-item>
        <div class="mb-2 text-sm font-medium">
          {{ $t('cms.site.fields.columns') }}
          <span class="ml-1 text-muted-foreground">{{ draft.columns.length }}</span>
        </div>
        <ItemCard
          v-for="(column, index) in draft.columns"
          :key="index"
          :description="linkTexts(column.links)"
          :expanded="openIndex === index"
          :index="index"
          :name="column.title"
          :total="draft.columns.length"
          @move="moveItem(draft.columns, index, $event)"
          @remove="removeItem(draft.columns, index)"
          @toggle="toggleItem(index)"
        >
          <a-form-item :label="$t('cms.site.fields.columnTitle')">
            <a-input v-model:value="column.title" data-item-title :maxlength="20" />
          </a-form-item>
          <a-form-item :label="$t('cms.site.fields.links')">
            <a-textarea v-model:value="column.links" :rows="3" />
          </a-form-item>
        </ItemCard>
        <a-button
          v-if="draft.columns.length < 4"
          block
          class="mb-4"
          type="dashed"
          @click="addItem(draft.columns, { links: '', title: '' })"
        >
          <template #icon><IconifyIcon class="mr-1" icon="lucide:plus" /></template>
          {{ $t('cms.site.add') }}{{ $t('cms.site.fields.columns') }}
        </a-button>
        <a-form-item :label="$t('cms.site.fields.icp')">
          <a-input v-model:value="draft.icp" :maxlength="40" />
        </a-form-item>
      </template>
    </a-form>
    <template #footer>
      <div class="flex justify-end gap-2">
        <a-button @click="open = false">{{ $t('cms.site.cancel') }}</a-button>
        <a-button :loading="saving" type="primary" @click="save">
          {{ $t('cms.site.save') }}
        </a-button>
      </div>
    </template>
  </a-drawer>
</template>

<style scoped>
.site-editor-row {
  display: flex;
  gap: 12px;
}
</style>
