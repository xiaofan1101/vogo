<script lang="ts" setup>
import type { PropConfig, VisualField } from './field-library';

import type { GenApi } from '#/api/dev/gen';

import { computed } from 'vue';

import { $t } from '#/locales';

import { isManagedColumn, isReferenceCandidate, referenceTableOptions } from './column-rules';
import {
  commonFormProps,
  commonTableProps,
  defaultFormProps,
  defaultTableProps,
  designTypes,
  getDesignTypeLabel,
} from './field-library';
import { queryModes } from './query-modes';

defineOptions({ name: 'FieldPropertyPanel' });

const props = defineProps<{
  field?: null | VisualField;
  selects: GenApi.SelectsData;
  tableOptions: GenApi.TableItem[];
  tableName: string;
}>();

const emit = defineEmits<{
  'update:field': [field: VisualField];
}>();

const refTables = computed(() => referenceTableOptions(props.tableName, props.selects.refTables));

const designTypeOptions = computed(() =>
  Object.entries(designTypes.value).map(([value, config]) => ({
    label: config.label,
    value,
  })),
);

const tablePropConfigs = computed(() => {
  if (!props.field) return commonTableProps.value;
  return designTypes.value[props.field.designType]?.table || commonTableProps.value;
});

const formPropConfigs = computed(() => {
  if (!props.field) return commonFormProps.value;
  return designTypes.value[props.field.designType]?.form || commonFormProps.value;
});

const queryOptions = computed(() => {
  if (!props.field) return [];
  const labels: Record<string, string> = {
    '=': $t('dev.texts.equals'),
    'LIKE %...%': $t('dev.texts.contains'),
    BETWEEN: $t('dev.texts.range'),
    '>': $t('dev.texts.greaterThan'),
    '<': $t('dev.texts.lessThan'),
  };
  return queryModes(props.field.goType, props.field.dbType).map((value) => ({
    value,
    label: labels[value] ?? value,
  }));
});

const flagOptions = computed(() => [
  { label: $t('dev.texts.yes'), value: 1 },
  { label: $t('dev.texts.no'), value: 0 },
]);

const tableSelectOptions = computed(() =>
  props.tableOptions.map((item) => ({
    label: `${item.tableName} (${item.tableComment || $t('dev.texts.noTableDescription')})`,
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
  emit('update:field', {
    ...cloneField(field),
    [key]: value,
  });
}

function handleDesignTypeChange(type: string) {
  if (!props.field) return;
  // 已经建表，控件只决定展示，不能替换实际列的物理类型、查询条件或通用布局。
  emit('update:field', {
    ...cloneField(props.field),
    designType: type,
    _formProps: { ...defaultFormProps(type), span: props.field._formProps?.span },
    _tableProps: { ...defaultTableProps(type), ...props.field._tableProps },
  });
}

function optionsToText(value: unknown) {
  if (typeof value === 'string') return value;
  if (!Array.isArray(value)) return '';
  return value
    .map((item) => {
      if (!item || typeof item !== 'object') return '';
      const record = item as { label?: string; value?: string };
      return `${record.label || record.value || ''}:${record.value || ''}`;
    })
    .filter(Boolean)
    .join('\n');
}

function updateOptions(field: VisualField, key: string, value: string) {
  const nextField = cloneField(field);
  nextField._formProps = { ...getFormProps(field), [key]: value };
  emit('update:field', nextField);
}

function propValue(field: VisualField, scope: 'form' | 'table', item: PropConfig): unknown {
  const propsData = scope === 'form' ? getFormProps(field) : getTableProps(field);
  return propsData[item.key];
}

/** 开关的开、关值默认是布尔值，只在文本框里转成文字，保留原配置类型。 */
function scalarPropValue(
  field: VisualField,
  scope: 'form' | 'table',
  item: PropConfig,
): number | string | undefined {
  const value = propValue(field, scope, item);
  if (item.type === 'input' && typeof value === 'boolean') return String(value);
  return typeof value === 'number' || typeof value === 'string' ? value : undefined;
}

function setPropValue(
  field: VisualField,
  scope: 'form' | 'table',
  item: PropConfig,
  value: unknown,
) {
  const nextField = cloneField(field);
  if (scope === 'form') {
    nextField._formProps = { ...getFormProps(field), [item.key]: value };
  } else {
    nextField._tableProps = { ...getTableProps(field), [item.key]: value };
  }
  emit('update:field', nextField);
}
</script>

<template>
  <div class="field-property-panel">
    <a-empty
      v-if="!field"
      :description="$t('dev.texts.selectAFieldInTheCenterAreaToViewItsProperties')"
    />
    <template v-else>
      <div class="mb-4">
        <div class="text-base font-medium">{{ field.comment || field.name }}</div>
        <div class="mt-1 text-xs text-gray-500">
          {{ field.name }} · {{ getDesignTypeLabel(field.designType) }}
        </div>
      </div>

      <a-form :label-col="{ span: 8 }" label-align="left" size="small">
        <a-divider orientation="left">{{ $t('dev.texts.generalConfiguration') }}</a-divider>
        <a-form-item :label="$t('dev.texts.designType')">
          <a-select
            :options="designTypeOptions"
            :value="field.designType"
            show-search
            @change="handleDesignTypeChange"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.fieldDescription2')">
          <a-input :value="field.comment" @update:value="updateField(field, 'comment', $event)" />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.fieldName')">
          <a-input :value="field.name" readonly />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.databaseType')">
          <a-input :value="field.dbType" readonly />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.goType')">
          <a-input :value="field.goType" readonly />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.typescriptType')">
          <a-input :value="field.tsType" readonly />
        </a-form-item>
        <a-form-item v-if="isReferenceCandidate(field)" :label="$t('dev.texts.referenceTable')">
          <a-select
            :value="field.refTable || undefined"
            :options="refTables"
            allow-clear
            data-test="ref-table"
            show-search
            @update:value="updateField(field, 'refTable', $event ?? '')"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.queryOperator')">
          <a-select
            :disabled="queryOptions.length === 0"
            :options="queryOptions"
            :value="queryOptions.length ? field.queryWhere : undefined"
            @update:value="updateField(field, 'queryWhere', $event)"
          />
        </a-form-item>

        <a-divider orientation="left">{{ $t('dev.texts.fieldSwitches') }}</a-divider>
        <a-form-item :label="$t('dev.texts.primaryKey')">
          <a-segmented :options="flagOptions" :value="field.isPk" disabled />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.list')">
          <a-segmented
            :options="flagOptions"
            :value="field.isList"
            @update:value="updateField(field, 'isList', $event)"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.edit2')">
          <a-segmented
            :disabled="isManagedColumn(field.name)"
            :options="flagOptions"
            :value="field.isEdit"
            @update:value="updateField(field, 'isEdit', $event)"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.search')">
          <a-segmented
            :options="flagOptions"
            :disabled="queryOptions.length === 0"
            :value="queryOptions.length ? field.isQuery : 0"
            @update:value="updateField(field, 'isQuery', $event)"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.required')">
          <a-segmented
            :options="flagOptions"
            :value="field.isRequired"
            @update:value="updateField(field, 'isRequired', $event)"
          />
        </a-form-item>

        <a-divider orientation="left">{{ $t('dev.texts.tableProperties') }}</a-divider>
        <a-form-item
          v-for="item in tablePropConfigs"
          :key="`table-${item.key}`"
          :label="item.label"
        >
          <a-input
            v-if="item.type === 'input'"
            :placeholder="item.placeholder"
            :value="scalarPropValue(field, 'table', item)"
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
            :value="scalarPropValue(field, 'table', item)"
            @update:value="setPropValue(field, 'table', item, $event)"
          />
          <a-switch
            v-else
            :checked="Boolean(propValue(field, 'table', item))"
            @update:checked="setPropValue(field, 'table', item, $event)"
          />
        </a-form-item>

        <a-divider orientation="left">{{ $t('dev.texts.formProperties') }}</a-divider>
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
            :value="scalarPropValue(field, 'form', item)"
            show-search
            @update:value="setPropValue(field, 'form', item, $event)"
          />
          <a-input
            v-else-if="item.type === 'input'"
            :placeholder="item.placeholder"
            :value="scalarPropValue(field, 'form', item)"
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
            :value="scalarPropValue(field, 'form', item)"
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
