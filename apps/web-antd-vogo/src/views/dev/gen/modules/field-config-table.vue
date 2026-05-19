<script lang="ts" setup>
import { computed, ref } from "vue";

import { IconifyIcon } from "@vben/icons";

import { message } from "ant-design-vue";

import { type GenApi, getGenColumnListApi } from "#/api/dev/gen";

import {
  baseFields,
  commonFields,
  createFieldFromPreset,
  defaultFormProps,
  defaultTableProps,
  designTypes,
  type FieldPreset,
  getDesignTypeLabel,
  guessDesignType,
  guessQueryType,
  seniorFields,
  type VisualField,
} from "./field-library";
import FieldPropertyPanel from "./field-property-panel.vue";

defineOptions({ name: "FieldConfigTable" });

const props = defineProps<{
  modelValue: VisualField[];
  schemaName?: string;
  selects: GenApi.SelectsData;
  tableName?: string;
  tableOptions: GenApi.TableItem[];
}>();

const emit = defineEmits<{
  "update:modelValue": [fields: VisualField[]];
}>();

const selectedIndex = ref(0);
const activeCollapse = ref(["common", "base", "senior"]);
const draggingPreset = ref<FieldPreset | null>(null);
const draggingFieldIndex = ref<null | number>(null);

const selectedField = computed(() => props.modelValue[selectedIndex.value] || null);

const fieldGroups = [
  { fields: commonFields, key: "common", title: "常用字段" },
  { fields: baseFields, key: "base", title: "基础字段" },
  { fields: seniorFields, key: "senior", title: "高级字段" },
];

const relationFields = computed(() =>
  props.modelValue.filter((field) => ["remoteSelect", "remoteSelects"].includes(field.designType)),
);

function updateFields(fields: VisualField[]) {
  emit("update:modelValue", fields);
}

function updateSelectedField(field: VisualField) {
  const nextFields = [...props.modelValue];
  if (!nextFields[selectedIndex.value]) return;
  nextFields[selectedIndex.value] = field;
  updateFields(nextFields);
}

function usedFieldNames() {
  return new Set(props.modelValue.map((field) => field.name));
}

function addPresetField(preset: FieldPreset, insertIndex = props.modelValue.length) {
  const nextFields = [...props.modelValue];
  const field = createFieldFromPreset(preset, usedFieldNames());
  nextFields.splice(insertIndex, 0, field);
  updateFields(nextFields);
  selectedIndex.value = insertIndex;
}

function removeField(index: number) {
  const nextFields = props.modelValue.filter((_, itemIndex) => itemIndex !== index);
  updateFields(nextFields);
  selectedIndex.value = Math.min(index, Math.max(nextFields.length - 1, 0));
}

function cloneField(index: number) {
  const source = props.modelValue[index];
  if (!source) return;
  const usedNames = usedFieldNames();
  const nextField = createFieldFromPreset(source, usedNames);
  const nextFields = [...props.modelValue];
  nextFields.splice(index + 1, 0, nextField);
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
    addPresetField(draggingPreset.value);
    draggingPreset.value = null;
  }
}

async function handleSyncFromDatabase() {
  if (!props.tableName) {
    message.warning("请先选择数据库表");
    return;
  }
  const columns = await getGenColumnListApi(props.tableName, props.schemaName || "shared");
  const nextFields = columns.map((column) => tableColumnToField(column));
  updateFields(nextFields);
  selectedIndex.value = 0;
  message.success("字段同步完成");
}

function tableColumnToField(column: GenApi.ColumnItem): VisualField {
  const designType = guessDesignType(column.sqlType, column.name);
  const config = (designTypes[designType] || designTypes.string) as NonNullable<
    (typeof designTypes)[string]
  >;
  return {
    comment: column.comment || column.name,
    dbType: column.sqlType,
    defaultValue: "",
    designType,
    goType: column.goType || config.defaultGoType,
    index: column.index,
    isEdit: column.isPrimary || column.name === "tenant_id" ? 0 : 1,
    isList: column.name === "deleted_at" || column.name === "updated_at" ? 0 : 1,
    isPk: column.isPrimary ? 1 : 0,
    isQuery: column.isPrimary ? 0 : 1,
    isRequired: column.isNullable ? 0 : 1,
    length: column.length,
    name: column.name,
    nullable: column.isNullable,
    queryType: guessQueryType(column.sqlType),
    tsType: column.tsType || config.defaultTsType,
    _formProps: defaultFormProps(designType),
    _tableProps: defaultTableProps(designType),
  };
}

function statusColor(field: VisualField) {
  return designTypes[field.designType]?.color || "default";
}
</script>

<template>
  <div class="field-config-table grid grid-cols-1 gap-4 xl:grid-cols-[260px_minmax(0,1fr)_360px]">
    <a-card class="field-library" size="small" title="字段库">
      <a-collapse v-model:active-key="activeCollapse" :bordered="false">
        <a-collapse-panel v-for="group in fieldGroups" :key="group.key" :header="group.title">
          <div class="field-library__chips">
            <button
              v-for="field in group.fields"
              :key="`${group.key}-${field.name}`"
              class="field-library__chip"
              draggable="true"
              type="button"
              @click="addPresetField(field)"
              @dragstart="handleLibraryDrag(field)"
            >
              <IconifyIcon :icon="designTypes[field.designType]?.icon || 'lucide:square'" />
              <span>{{ field.comment }}</span>
            </button>
          </div>
        </a-collapse-panel>
      </a-collapse>
    </a-card>

    <a-card size="small">
      <template #title>
        <div class="flex items-center justify-between">
          <span>字段列表</span>
          <a-space>
            <a-tag v-if="relationFields.length > 0" color="blue">
              关联字段 {{ relationFields.length }}
            </a-tag>
            <a-button size="small" @click="handleSyncFromDatabase">同步数据库字段</a-button>
          </a-space>
        </div>
      </template>

      <a-tabs>
        <a-tab-pane key="main" tab="主表字段">
          <div class="design-area" @dragover.prevent @drop="handleDropToDesign">
            <a-empty
              v-if="modelValue.length === 0"
              description="从左侧字段库拖入字段，或点击字段快速添加"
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
                  <span>{{ field.comment || field.name }}</span>
                  <a-tag :color="statusColor(field)">
                    {{ getDesignTypeLabel(field.designType) }}
                  </a-tag>
                </div>
                <div class="field-card__meta">
                  {{ field.name }} · {{ field.dbType }} · {{ field.goType }} / {{ field.tsType }}
                </div>
                <div class="field-card__tags">
                  <a-tag v-if="field.isPk" color="red">主键</a-tag>
                  <a-tag v-if="field.isList" color="blue">列</a-tag>
                  <a-tag v-if="field.isEdit" color="green">编</a-tag>
                  <a-tag v-if="field.isQuery" color="purple">搜:{{ field.queryType }}</a-tag>
                  <a-tag v-if="field.isRequired" color="orange">必填</a-tag>
                </div>
              </div>
              <a-space>
                <a-button size="small" type="link" @click.stop="cloneField(index)">复制</a-button>
                <a-button danger size="small" type="link" @click.stop="removeField(index)">
                  删除
                </a-button>
              </a-space>
            </div>
          </div>
        </a-tab-pane>
        <a-tab-pane
          v-for="field in relationFields"
          :key="`rel-${field.name}`"
          :tab="`${field.comment}关联`"
        >
          <a-alert
            :message="`关联表：${field._formProps?.['remote-table'] || '未配置'}`"
            description="远程选择字段会根据右侧属性中的关联表、显示字段和值字段生成对应配置。"
            show-icon
            type="info"
          />
        </a-tab-pane>
      </a-tabs>
    </a-card>

    <a-card class="field-property-card" size="small" title="属性配置">
      <FieldPropertyPanel
        :field="selectedField"
        :selects="selects"
        :table-options="tableOptions"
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

.field-library__chip {
  display: flex;
  gap: 8px;
  align-items: center;
  min-height: 36px;
  padding: 0 10px;
  text-align: left;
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
