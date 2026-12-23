<script lang="ts" setup>
import type { VisualField } from './field-library';

import type { GenApi } from '#/api/dev/gen';

import { computed } from 'vue';

import { $t } from '#/locales';

import {
  changeControl,
  changeReference,
  referenceTableOptions,
  setEditable,
  showReference,
} from './column-rules';
import ControlProperties from './control-properties.vue';
import {
  controlLabel,
  controlOptions,
  controls,
  formRoleOptions,
  isManagedColumn,
  queryOptions,
} from './controls';

defineOptions({ name: 'FieldPropertyPanel' });
const props = withDefaults(
  defineProps<{
    field?: null | VisualField;
    selects: GenApi.SelectsData;
    tableName: string;
    genType?: number;
    gridCols?: number;
  }>(),
  { field: null, genType: 10, gridCols: 2 },
);
const emit = defineEmits<{ 'update:field': [field: VisualField] }>();
const flags = computed(() => [
  { label: $t('dev.texts.yes'), value: 1 },
  { label: $t('dev.texts.no'), value: 0 },
]);
const switches = computed(
  () =>
    [
      { key: 'isPrimary', label: $t('dev.texts.primaryKey'), disabled: true },
      { key: 'isList', label: $t('dev.texts.list'), disabled: props.field?.formMode === 'Json' },
      {
        key: 'isEdit',
        label: $t('dev.texts.edit2'),
        hidden: isManagedColumn(props.field?.name ?? ''),
      },
      { key: 'isQuery', label: $t('dev.texts.search'), disabled: queries.value.length === 0 },
      { key: 'required', label: $t('dev.texts.required') },
      { key: 'unique', label: $t('dev.texts.unique') },
      { key: 'isExport', label: $t('dev.texts.export') },
      { key: 'isSort', label: $t('dev.texts.defaultOrder') },
    ] as const,
);
const roles = computed(() =>
  props.field ? formRoleOptions(props.field, props.selects.formRoles) : [],
);
const queries = computed(() =>
  queryOptions(props.field?.formMode ?? '', props.selects.queryWheres),
);
function updateField<K extends keyof VisualField>(
  field: VisualField,
  key: K,
  value: VisualField[K],
) {
  const next = { ...field, [key]: value };
  if (key === 'isEdit') setEditable(next, next.isEdit);
  emit('update:field', next);
}
function selectMode(field: VisualField, mode: string) {
  const next = { ...field };
  changeControl(next, mode, props.genType, props.tableName);
  emit('update:field', next);
}
function selectReference(field: VisualField, value?: string) {
  const next = { ...field };
  changeReference(next, value ?? '', props.genType, props.tableName);
  emit('update:field', next);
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
        <div class="text-base font-medium">{{ field.dc || field.name }}</div>
        <div class="mt-1 text-xs text-gray-500">
          {{ field.name }} · {{ controlLabel(field.formMode, selects.formModes) }}
        </div>
      </div>
      <a-form :label-col="{ span: 8 }" label-align="left" size="small">
        <a-divider orientation="left">{{ $t('dev.texts.generalConfiguration') }}</a-divider>
        <a-form-item :label="$t('dev.texts.designType')" required>
          <a-select
            :options="controlOptions(field, genType, selects.formModes)"
            :value="field.formMode || undefined"
            show-search
            option-filter-prop="label"
            @update:value="selectMode(field, $event)"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.fieldDescription2')">
          <a-input :value="field.dc" @update:value="updateField(field, 'dc', $event)" />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.fieldName')"
          ><a-input :value="field.name" readonly
        /></a-form-item>
        <a-form-item :label="$t('dev.texts.databaseType')"
          ><a-input :value="field.sqlType" readonly
        /></a-form-item>
        <a-form-item :label="$t('dev.texts.goType')"
          ><a-input :value="field.goType" readonly
        /></a-form-item>
        <a-form-item :label="$t('dev.texts.typescriptType')"
          ><a-input :value="field.tsType" readonly
        /></a-form-item>
        <a-form-item
          v-if="controls[field.formMode]?.source === 'dict'"
          :label="$t('dev.texts.bindDictionary')"
          required
        >
          <a-select
            :value="field.dictType || undefined"
            :options="selects.dictTypes"
            allow-clear
            show-search
            option-filter-prop="label"
            @update:value="updateField(field, 'dictType', $event ?? '')"
          />
        </a-form-item>
        <a-form-item v-if="showReference(field)" :label="$t('dev.texts.referenceTable')" required>
          <a-select
            :value="field.refTable || undefined"
            :options="referenceTableOptions(field, tableName, selects.refTables, genType)"
            allow-clear
            data-test="ref-table"
            option-filter-prop="label"
            show-search
            @update:value="selectReference(field, $event)"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.queryOperator')">
          <a-select
            :disabled="!queries.length"
            :options="queries"
            :value="field.queryWhere || undefined"
            @update:value="updateField(field, 'queryWhere', $event)"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.validationRule')">
          <a-select
            :options="roles"
            :disabled="roles.length <= 1"
            :value="field.formRole"
            @update:value="updateField(field, 'formRole', $event)"
          />
        </a-form-item>
        <a-divider orientation="left">{{ $t('dev.texts.fieldSwitches') }}</a-divider>
        <template v-for="item in switches" :key="item.key">
          <a-form-item
            v-if="!('hidden' in item && item.hidden)"
            :label="item.label"
            :tooltip="item.key === 'unique' ? $t('dev.texts.uniqueIndexRequired') : undefined"
          >
            <a-segmented
              :disabled="'disabled' in item && item.disabled"
              :value="field[item.key] ? 1 : 0"
              :options="flags"
              @update:value="updateField(field, item.key, $event === 1)"
            />
          </a-form-item>
        </template>
        <a-divider orientation="left">{{ $t('dev.texts.tableProperties') }}</a-divider>
        <a-form-item :label="$t('dev.texts.columnWidth')">
          <a-input-number
            :value="field.width"
            :precision="0"
            :min="0"
            :max="2000"
            class="w-full"
            @update:value="updateField(field, 'width', Number($event ?? 0))"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.alignment')">
          <a-select
            :value="field.align"
            :options="selects.tableAligns"
            @update:value="updateField(field, 'align', $event)"
          />
        </a-form-item>
        <a-divider orientation="left">{{ $t('dev.texts.formProperties') }}</a-divider>
        <a-form-item :label="$t('dev.texts.gridWidth')">
          <a-select
            :value="field.formGridSpan"
            :options="
              Array.from({ length: gridCols }, (_, i) => ({ value: i + 1, label: String(i + 1) }))
            "
            @update:value="updateField(field, 'formGridSpan', $event)"
          />
        </a-form-item>
        <ControlProperties :column="field" @update:props="updateField(field, 'props', $event)" />
      </a-form>
    </template>
  </div>
</template>
