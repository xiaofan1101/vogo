<script lang="ts" setup>
import type { FieldPreset, VisualField } from './field-library';

import type { GenApi } from '#/api/dev/gen';

import { computed, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

import { needsReference, normalizeColumn } from './column-rules';
import { allowedControls, controlLabel, controls, queryModes } from './controls';
import { baseFields, commonFields, seniorFields } from './field-library';
import FieldPropertyPanel from './field-property-panel.vue';

defineOptions({ name: 'FieldConfigTable' });

const props = defineProps<{
  modelValue: VisualField[];
  selects: GenApi.SelectsData;
  schemaFields: VisualField[];
  tableName: string;
  syncing?: boolean;
  genType?: number;
  gridCols?: number;
}>();

const emit = defineEmits<{
  sync: [];
  'update:modelValue': [fields: VisualField[]];
}>();

const selectedIndex = defineModel<number>('selectedIndex', { default: 0 });
const activeCollapse = ref(['table', 'common', 'base', 'senior']);
const draggingPreset = ref<FieldPreset | null>(null);
const draggingFieldIndex = ref<null | number>(null);

const selectedField = computed(() => props.modelValue[selectedIndex.value] || null);

const schema = computed(() => new Map(props.schemaFields.map((field) => [field.name, field])));
const fieldGroups = computed(() => {
  const groups = [
    { fields: commonFields.value, key: 'common', title: $t('dev.texts.commonFields') },
    { fields: baseFields.value, key: 'base', title: $t('dev.texts.basicFields') },
    { fields: seniorFields.value, key: 'senior', title: $t('dev.texts.advancedFields') },
  ];
  // 自定义列移出设计区后也能通过字段库加回。
  const presets = new Set(groups.flatMap((group) => group.fields.map((field) => field.name)));
  const custom = props.schemaFields
    .filter((field) => !presets.has(field.name))
    .map((field) => ({ name: field.name, comment: field.dc || field.name }));
  if (custom.length > 0)
    groups.unshift({ fields: custom, key: 'table', title: $t('dev.texts.mainTableFields') });
  return groups;
});

const relationFields = computed(() => props.modelValue.filter(needsReference));

function updateFields(fields: VisualField[]) {
  emit('update:modelValue', fields);
}

function updateSelectedField(field: VisualField) {
  const nextFields = [...props.modelValue];
  if (!nextFields[selectedIndex.value]) return;
  nextFields[selectedIndex.value] = field;
  updateFields(nextFields);
}

// 已有表上的预设只能选择或恢复真实列。重复点击定位到原字段，拖动则调整顺序。
function addPresetField(preset: FieldPreset, insertIndex?: number) {
  const actual = schema.value.get(preset.name);
  if (!actual) return;
  const existing = props.modelValue.findIndex((field) => field.name === actual.name);
  if (existing !== -1 && insertIndex === undefined) {
    selectedIndex.value = existing;
    return;
  }
  const nextFields = [...props.modelValue];
  const [field] = existing === -1 ? [actual] : nextFields.splice(existing, 1);
  if (!field) return;
  const target = Math.min(insertIndex ?? nextFields.length, nextFields.length);
  nextFields.splice(target, 0, field);
  updateFields(nextFields);
  selectedIndex.value = target;
}

function removeField(index: number) {
  const nextFields = props.modelValue.filter((_, itemIndex) => itemIndex !== index);
  updateFields(nextFields);
  selectedIndex.value = Math.min(index, Math.max(nextFields.length - 1, 0));
}

// 只把现有表中未使用的同类型编号列作为复制目标，编号可以不连续。
const copyTargets = computed(() => {
  const used = new Map(props.modelValue.map((field) => [field.name, field]));
  const targets = new Map<string, VisualField>();
  for (const target of props.schemaFields) {
    if (used.has(target.name)) continue;
    const match = /^(.+)_([1-9]\d*)$/.exec(target.name);
    if (!match?.[1] || Number(match[2]) < 2) continue;
    const source = used.get(match[1]);
    if (
      !source ||
      target.sqlType !== source.sqlType ||
      !allowedControls(target, props.genType ?? 10).includes(source.formMode)
    )
      continue;
    if (!targets.has(source.name)) targets.set(source.name, target);
  }
  return targets;
});

function cloneField(index: number) {
  const source = props.modelValue[index];
  const target = source && copyTargets.value.get(source.name);
  if (!source || !target) return;
  // 只复制控件和展示设置。列标识、索引、物理类型与引用始终属于目标列。
  const field = {
    ...target,
    formMode: source.formMode,
    isList: source.isList,
    isQuery: source.isQuery,
    queryWhere: source.queryWhere,
    props: { ...source.props },
    align: source.align,
    width: source.width,
    formGridSpan: source.formGridSpan,
    dictType: source.dictType,
  };
  const nextFields = [...props.modelValue];
  normalizeColumn(field, props.genType ?? 10);
  nextFields.splice(index + 1, 0, field);
  updateFields(nextFields);
  selectedIndex.value = index + 1;
}

function handleLibraryDrag(preset: FieldPreset) {
  draggingPreset.value = preset;
  draggingFieldIndex.value = null;
}

function handleFieldDrag(index: number) {
  draggingFieldIndex.value = index;
  draggingPreset.value = null;
}

function handleDropOnField(index: number) {
  if (draggingPreset.value) {
    addPresetField(draggingPreset.value, index);
    draggingPreset.value = null;
    return;
  }
  const fromIndex = draggingFieldIndex.value;
  if (fromIndex === null || fromIndex === index) return;
  const nextFields = [...props.modelValue];
  const [field] = nextFields.splice(fromIndex, 1);
  if (!field) return;
  nextFields.splice(index, 0, field);
  updateFields(nextFields);
  selectedIndex.value = index;
  draggingFieldIndex.value = null;
}

function handleDropToDesign() {
  if (draggingPreset.value) {
    addPresetField(draggingPreset.value, props.modelValue.length);
    draggingPreset.value = null;
  }
}

function handleSyncFromDatabase() {
  emit('sync');
}

function statusColor(field: VisualField) {
  return controls[field.formMode]?.source ? 'purple' : 'blue';
}
</script>

<template>
  <div class="field-config-table grid grid-cols-1 gap-4 xl:grid-cols-[260px_minmax(0,1fr)_360px]">
    <a-card class="field-library" size="small" :title="$t('dev.texts.fieldLibrary')">
      <a-collapse v-model:active-key="activeCollapse" :bordered="false">
        <a-collapse-panel v-for="group in fieldGroups" :key="group.key" :header="group.title">
          <div class="field-library__chips">
            <button
              v-for="field in group.fields"
              :key="`${group.key}-${field.name}`"
              class="field-library__chip"
              :disabled="!schema.has(field.name)"
              :draggable="schema.has(field.name)"
              type="button"
              @click="addPresetField(field)"
              @dragstart="handleLibraryDrag(field)"
            >
              <IconifyIcon
                :icon="schema.get(field.name)?.isPrimary ? 'lucide:key-round' : 'lucide:columns-3'"
              />
              <span>{{ field.comment }}</span>
            </button>
          </div>
        </a-collapse-panel>
      </a-collapse>
    </a-card>

    <a-card size="small">
      <template #title>
        <div class="flex items-center justify-between">
          <span>{{ $t('dev.texts.fieldList') }}</span>
          <a-space>
            <a-tag v-if="relationFields.length > 0" color="blue">
              {{ $t('dev.texts.relatedField') }} {{ relationFields.length }}
            </a-tag>
            <a-button size="small" :loading="syncing" @click="handleSyncFromDatabase">
              {{ $t('dev.texts.synchronizeDatabaseFields') }}
            </a-button>
          </a-space>
        </div>
      </template>

      <a-tabs>
        <a-tab-pane key="main" :tab="$t('dev.texts.mainTableFields')">
          <div class="design-area" @dragover.prevent @drop="handleDropToDesign">
            <a-empty
              v-if="modelValue.length === 0"
              :description="$t('dev.texts.dragFieldsFromTheLibraryOnTheLeftOrClickAFieldToAddIt')"
            />
            <div
              v-for="(field, index) in modelValue"
              :key="`${field.name}-${index}`"
              class="field-card"
              :class="{ 'field-card--active': selectedIndex === index }"
              draggable="true"
              @click="selectedIndex = index"
              @dragstart="handleFieldDrag(index)"
              @drop.prevent.stop="handleDropOnField(index)"
              @dragover.prevent
            >
              <div class="field-card__drag">
                <IconifyIcon icon="lucide:grip-vertical" />
              </div>
              <div class="field-card__main">
                <div class="field-card__title">
                  <span>{{ field.dc || field.name }}</span>
                  <a-tag :color="statusColor(field)">
                    {{ controlLabel(field.formMode, selects.formModes) }}
                  </a-tag>
                </div>
                <div class="field-card__meta">
                  {{ field.name }} · {{ field.sqlType }} · {{ field.goType }} / {{ field.tsType }}
                </div>
                <div class="field-card__tags">
                  <a-tag v-if="field.isPrimary" color="red">{{ $t('dev.texts.primaryKey') }}</a-tag>
                  <a-tag v-if="field.isList" color="blue">{{ $t('dev.texts.columns') }}</a-tag>
                  <a-tag v-if="field.isEdit" color="green">{{ $t('dev.texts.edit') }}</a-tag>
                  <a-tag v-if="field.isQuery && queryModes(field.formMode).length" color="purple">
                    {{ $t('dev.texts.search2') }}{{ field.queryWhere }}
                  </a-tag>
                  <a-tag v-if="field.required" color="orange">
                    {{ $t('dev.texts.required') }}
                  </a-tag>
                </div>
              </div>
              <a-space>
                <a-button
                  size="small"
                  type="link"
                  :disabled="!copyTargets.has(field.name)"
                  @click.stop="cloneField(index)"
                >
                  {{ $t('dev.texts.copy') }}
                </a-button>
                <a-button danger size="small" type="link" @click.stop="removeField(index)">
                  {{ $t('dev.texts.delete') }}
                </a-button>
              </a-space>
            </div>
          </div>
        </a-tab-pane>
        <a-tab-pane
          v-for="field in relationFields"
          :key="`rel-${field.name}`"
          :tab="$t('dev.texts.arg0Relation', { arg0: field.dc })"
        >
          <a-alert
            :message="
              $t('dev.texts.relatedTableArg0', {
                arg0: field.refTable || $t('dev.texts.notConfigured'),
              })
            "
            show-icon
            type="info"
          />
        </a-tab-pane>
      </a-tabs>
    </a-card>

    <a-card class="field-property-card" size="small" :title="$t('dev.texts.propertyConfiguration')">
      <FieldPropertyPanel
        :field="selectedField"
        :table-name="tableName"
        :selects="selects"
        :gen-type="genType"
        :grid-cols="gridCols"
        @update:field="updateSelectedField"
      />
    </a-card>
  </div>
</template>

<style scoped>
.field-library__chips {
  display: grid;
  gap: 8px;
}

.field-library__chip:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}

.field-library__chip {
  display: flex;
  gap: 8px;
  align-items: center;
  min-height: 36px;
  padding: 0 10px;
  text-align: start;
  cursor: grab;
  background: hsl(var(--background));
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
}

.field-library__chip:hover {
  color: #1677ff;
  border-color: #1677ff;
}

.design-area {
  display: grid;
  gap: 10px;
  min-height: 420px;
}

.field-card {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 10px;
  align-items: flex-start;
  padding: 12px;
  cursor: pointer;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.field-card--active {
  border-color: #1677ff;
  box-shadow: 0 0 0 2px rgb(22 119 255 / 12%);
}

.field-card__drag {
  padding-top: 2px;
  color: #999;
  cursor: grab;
}

.field-card__main {
  min-width: 0;
}

.field-card__title {
  display: flex;
  gap: 8px;
  align-items: center;
  font-weight: 500;
}

.field-card__meta {
  margin-top: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 12px;
  color: #8c8c8c;
  white-space: nowrap;
}

.field-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 8px;
}

.field-property-card :deep(.ant-card-body) {
  max-height: 760px;
  overflow: auto;
}
</style>
