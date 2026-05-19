<script lang="ts" setup>
import { computed } from "vue";

import { type GenApi } from "#/api/dev/gen";

import {
  commonFormProps,
  commonTableProps,
  defaultFormProps,
  defaultTableProps,
  designTypes,
  getDesignTypeLabel,
  type PropConfig,
  type VisualField,
} from "./field-library";

defineOptions({ name: "FieldPropertyPanel" });

const props = defineProps<{
  field?: null | VisualField;
  selects: GenApi.SelectsData;
  tableOptions: GenApi.TableItem[];
}>();

const emit = defineEmits<{
  "update:field": [field: VisualField];
}>();

const designTypeOptions = computed(() =>
  Object.entries(designTypes).map(([value, config]) => ({
    label: config.label,
    value,
  })),
);

const tablePropConfigs = computed(() => {
  if (!props.field) return commonTableProps;
  return designTypes[props.field.designType]?.table || commonTableProps;
});

const formPropConfigs = computed(() => {
  if (!props.field) return commonFormProps;
  return designTypes[props.field.designType]?.form || commonFormProps;
});

const queryTypeOptions = [
  { label: "等于", value: "eq" },
  { label: "包含", value: "like" },
  { label: "范围", value: "between" },
  { label: "大于", value: "gt" },
  { label: "小于", value: "lt" },
];

const flagOptions = [
  { label: "是", value: 1 },
  { label: "否", value: 0 },
];

const tableSelectOptions = computed(() =>
  props.tableOptions.map((item) => ({
    label: `${item.tableName} (${item.tableComment || "未设置表说明"})`,
    value: item.tableName,
  })),
);

function getFormProps(field: VisualField) {
  return field._formProps || defaultFormProps(field.designType);
}

function getTableProps(field: VisualField) {
  return field._tableProps || defaultTableProps(field.designType);
}

function cloneField(field: VisualField): VisualField {
  return {
    ...field,
    _formProps: { ...getFormProps(field) },
    _tableProps: { ...getTableProps(field) },
  };
}

function updateField<K extends keyof VisualField>(
  field: VisualField,
  key: K,
  value: VisualField[K],
) {
  emit("update:field", {
    ...cloneField(field),
    [key]: value,
  });
}

function handleDesignTypeChange(type: string) {
  if (!props.field) return;
  const config = designTypes[type];
  const nextField = cloneField(props.field);
  emit("update:field", {
    ...nextField,
    dbType: config?.defaultDbType || nextField.dbType,
    designType: type,
    goType: config?.defaultGoType || nextField.goType,
    tsType: config?.defaultTsType || nextField.tsType,
    _formProps: defaultFormProps(type),
    _tableProps: defaultTableProps(type),
  });
}

function optionsToText(value: unknown) {
  if (typeof value === "string") return value;
  if (!Array.isArray(value)) return "";
  return value
    .map((item) => {
      if (!item || typeof item !== "object") return "";
      const record = item as { label?: string; value?: string };
      return `${record.label || record.value || ""}:${record.value || ""}`;
    })
    .filter(Boolean)
    .join("\n");
}

function updateOptions(field: VisualField, key: string, value: string) {
  const nextField = cloneField(field);
  nextField._formProps = { ...getFormProps(field), [key]: value };
  emit("update:field", nextField);
}

function propValue(field: VisualField, scope: "form" | "table", item: PropConfig) {
  const propsData = scope === "form" ? getFormProps(field) : getTableProps(field);
  return propsData[item.key] as any;
}

function setPropValue(
  field: VisualField,
  scope: "form" | "table",
  item: PropConfig,
  value: unknown,
) {
  const nextField = cloneField(field);
  if (scope === "form") {
    nextField._formProps = { ...getFormProps(field), [item.key]: value };
  } else {
    nextField._tableProps = { ...getTableProps(field), [item.key]: value };
  }
  emit("update:field", nextField);
}
</script>

<template>
  <div class="field-property-panel">
    <a-empty v-if="!field" description="点击中间区域的字段查看属性" />
    <template v-else>
      <div class="mb-4">
        <div class="text-base font-medium">{{ field.comment || field.name }}</div>
        <div class="mt-1 text-xs text-gray-500">
          {{ field.name }} · {{ getDesignTypeLabel(field.designType) }}
        </div>
      </div>

      <a-form :label-col="{ span: 8 }" label-align="left" size="small">
        <a-divider orientation="left">通用配置</a-divider>
        <a-form-item label="设计类型">
          <a-select
            :options="designTypeOptions"
            :value="field.designType"
            show-search
            @change="handleDesignTypeChange"
          />
        </a-form-item>
        <a-form-item label="字段说明">
          <a-input :value="field.comment" @update:value="updateField(field, 'comment', $event)" />
        </a-form-item>
        <a-form-item label="字段名">
          <a-input :value="field.name" @update:value="updateField(field, 'name', $event)" />
        </a-form-item>
        <a-form-item label="数据库类型">
          <a-input :value="field.dbType" @update:value="updateField(field, 'dbType', $event)" />
        </a-form-item>
        <a-form-item label="Go类型">
          <a-input :value="field.goType" @update:value="updateField(field, 'goType', $event)" />
        </a-form-item>
        <a-form-item label="TS类型">
          <a-input :value="field.tsType" @update:value="updateField(field, 'tsType', $event)" />
        </a-form-item>
        <a-form-item label="查询方式">
          <a-select
            :options="queryTypeOptions"
            :value="field.queryType"
            @update:value="updateField(field, 'queryType', $event)"
          />
        </a-form-item>

        <a-divider orientation="left">字段开关</a-divider>
        <a-form-item label="主键">
          <a-segmented
            :options="flagOptions"
            :value="field.isPk"
            @update:value="updateField(field, 'isPk', $event)"
          />
        </a-form-item>
        <a-form-item label="列表">
          <a-segmented
            :options="flagOptions"
            :value="field.isList"
            @update:value="updateField(field, 'isList', $event)"
          />
        </a-form-item>
        <a-form-item label="编辑">
          <a-segmented
            :options="flagOptions"
            :value="field.isEdit"
            @update:value="updateField(field, 'isEdit', $event)"
          />
        </a-form-item>
        <a-form-item label="查询">
          <a-segmented
            :options="flagOptions"
            :value="field.isQuery"
            @update:value="updateField(field, 'isQuery', $event)"
          />
        </a-form-item>
        <a-form-item label="必填">
          <a-segmented
            :options="flagOptions"
            :value="field.isRequired"
            @update:value="updateField(field, 'isRequired', $event)"
          />
        </a-form-item>

        <a-divider orientation="left">表格属性</a-divider>
        <a-form-item
          v-for="item in tablePropConfigs"
          :key="`table-${item.key}`"
          :label="item.label"
        >
          <a-input
            v-if="item.type === 'input'"
            :placeholder="item.placeholder"
            :value="propValue(field, 'table', item)"
            @update:value="setPropValue(field, 'table', item, $event)"
          />
          <a-input-number
            v-else-if="item.type === 'number'"
            class="w-full"
            :value="Number(propValue(field, 'table', item) || 0)"
            @update:value="setPropValue(field, 'table', item, $event)"
          />
          <a-select
            v-else-if="item.type === 'select'"
            allow-clear
            :options="item.options"
            :placeholder="item.placeholder"
            :value="propValue(field, 'table', item)"
            @update:value="setPropValue(field, 'table', item, $event)"
          />
          <a-switch
            v-else
            :checked="Boolean(propValue(field, 'table', item))"
            @update:checked="setPropValue(field, 'table', item, $event)"
          />
        </a-form-item>

        <a-divider orientation="left">表单属性</a-divider>
        <a-form-item v-for="item in formPropConfigs" :key="`form-${item.key}`" :label="item.label">
          <a-textarea
            v-if="item.type === 'options'"
            :auto-size="{ minRows: 3, maxRows: 6 }"
            :placeholder="item.placeholder"
            :value="optionsToText(propValue(field, 'form', item))"
            @update:value="updateOptions(field, item.key, $event)"
          />
          <a-select
            v-else-if="item.key === 'remote-table'"
            allow-clear
            :options="tableSelectOptions"
            :placeholder="item.placeholder"
            :value="propValue(field, 'form', item)"
            show-search
            @update:value="setPropValue(field, 'form', item, $event)"
          />
          <a-input
            v-else-if="item.type === 'input'"
            :placeholder="item.placeholder"
            :value="propValue(field, 'form', item)"
            @update:value="setPropValue(field, 'form', item, $event)"
          />
          <a-input-number
            v-else-if="item.type === 'number'"
            class="w-full"
            :value="Number(propValue(field, 'form', item) || 0)"
            @update:value="setPropValue(field, 'form', item, $event)"
          />
          <a-select
            v-else-if="item.type === 'select'"
            allow-clear
            :options="item.options"
            :placeholder="item.placeholder"
            :value="propValue(field, 'form', item)"
            @update:value="setPropValue(field, 'form', item, $event)"
          />
          <a-switch
            v-else
            :checked="Boolean(propValue(field, 'form', item))"
            @update:checked="setPropValue(field, 'form', item, $event)"
          />
        </a-form-item>
      </a-form>
    </template>
  </div>
</template>
