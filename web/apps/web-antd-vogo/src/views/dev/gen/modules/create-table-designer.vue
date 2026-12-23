<script lang="ts" setup>
import type { GenApi } from '#/api/dev/gen';

import { computed, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { createGenTableApi } from '#/api/dev/gen';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';

import { snakeToPascal } from './field-library';

defineOptions({ name: 'CreateTableDesigner' });

const emit = defineEmits<{
  created: [tableName: string, tableComment: string];
}>();

interface DesignerColumn {
  comment: string;
  defaultValue?: string;
  locked?: boolean;
  name: string;
  nullable: boolean;
  sqlType: string;
}

const formState = reactive({
  tableComment: '',
  tableName: '',
});

const loading = ref(false);
const maxColumns = 128;
const identifier = /^[a-z][a-z0-9_]*$/;
const publicColumnPresets: DesignerColumn[] = [
  {
    comment: $t('dev.texts.primaryKey'),
    locked: true,
    name: 'id',
    nullable: false,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.tenantId'),
    locked: true,
    name: 'tenant_id',
    nullable: false,
    sqlType: 'varchar(32)',
  },
  {
    comment: $t('dev.texts.status'),
    defaultValue: '1',
    name: 'status',
    nullable: true,
    sqlType: 'smallint',
  },
  {
    comment: $t('dev.texts.remarks'),
    name: 'remark',
    nullable: true,
    sqlType: 'text',
  },
  {
    comment: $t('dev.texts.createdBy'),
    locked: true,
    name: 'created_by',
    nullable: true,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.updatedBy'),
    locked: true,
    name: 'updated_by',
    nullable: true,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.deletedBy'),
    locked: true,
    name: 'deleted_by',
    nullable: true,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.createdAt'),
    defaultValue: 'NOW()',
    locked: true,
    name: 'created_at',
    nullable: false,
    sqlType: 'timestamptz',
  },
  {
    comment: $t('dev.texts.updatedAt'),
    defaultValue: 'NOW()',
    locked: true,
    name: 'updated_at',
    nullable: true,
    sqlType: 'timestamptz',
  },
  {
    comment: $t('dev.texts.deletedAt'),
    locked: true,
    name: 'deleted_at',
    nullable: true,
    sqlType: 'timestamptz',
  },
];
// 字段名可以修改，不能用它标识表格行，否则输入时会重建输入框并丢失焦点。
let nextRowId = 0;
function columnRow(column: DesignerColumn) {
  return { ...column, rowId: ++nextRowId };
}
const columns = ref([
  ...publicColumnPresets.map((column) => columnRow(column)),
  columnRow({
    comment: $t('dev.texts.name'),
    name: 'name',
    nullable: false,
    sqlType: 'varchar(128)',
  }),
]);

const tableColumns = computed(() => [
  { dataIndex: 'name', title: $t('dev.texts.fieldName'), width: 180 },
  { dataIndex: 'sqlType', title: $t('dev.texts.fieldType'), width: 170 },
  { dataIndex: 'comment', title: $t('dev.texts.fieldDescription2'), width: 200 },
  {
    align: 'center' as const,
    dataIndex: 'isPrimary',
    title: $t('dev.texts.primaryKey'),
    width: 100,
  },
  { align: 'center' as const, dataIndex: 'nullable', title: $t('dev.texts.nullable'), width: 70 },
  { dataIndex: 'defaultValue', title: $t('dev.texts.defaultValue'), width: 200 },
  createActionColumn(1),
]);

const multiValueType = 'jsonb-multi';
const sqlTypeOptions = [
  'bigint',
  'integer',
  'smallint',
  'boolean',
  'varchar(32)',
  'varchar(64)',
  'varchar(128)',
  'varchar(255)',
  'text',
  'numeric(12,2)',
  'timestamp',
  'date',
  'jsonb',
  'timestamptz',
].map((value) => ({ label: value, value }));
sqlTypeOptions.push({ label: $t('dev.texts.multiValueJson'), value: multiValueType });

const standardColumns = publicColumnPresets.filter((column) => column.locked);
const canSubmit = computed(() => formState.tableName.trim() && columns.value.length > 0);

const usedNames = computed(() => new Set(columns.value.map((column) => column.name.trim())));
const hasSort = computed(() => usedNames.value.has('sort'));
const missingCommon = computed(() =>
  publicColumnPresets.filter((item) => !usedNames.value.has(item.name)),
);
const full = computed(() => columns.value.length >= maxColumns);

function addSortColumn() {
  if (hasSort.value) return;
  columns.value.push(
    columnRow({
      comment: $t('dev.texts.sortOrder'),
      defaultValue: '0',
      name: 'sort',
      nullable: false,
      sqlType: 'integer',
    }),
  );
}

function addColumn() {
  let suffix = columns.value.length + 1;
  while (usedNames.value.has(`field_${suffix}`)) suffix++;
  columns.value.push(
    columnRow({
      comment: $t('dev.texts.newField'),
      name: `field_${suffix}`,
      nullable: true,
      sqlType: 'varchar(128)',
    }),
  );
}

function addCommonColumns() {
  columns.value.push(...missingCommon.value.map(columnRow));
}

function removeColumn(index: number) {
  if (!columns.value[index]?.locked) columns.value.splice(index, 1);
}

function validIdentifier(name: string, max: number) {
  if (name.length <= max && identifier.test(name)) return true;
  message.warning($t('dev.texts.identifierRule', { name, max }));
  return false;
}

function validateColumns() {
  const names = new Map<string, string>();
  for (const column of columns.value) {
    column.name = column.name.trim();
    if (!column.name || !column.sqlType) {
      message.warning($t('dev.texts.fieldNameAndFieldTypeAreRequired'));
      return false;
    }
    if (!validIdentifier(column.name, 63)) return false;
    if (column.name === 'sort' && !['integer', 'smallint'].includes(column.sqlType)) {
      message.warning(
        $t('dev.texts.controlInvalid', { name: 'sort', field: 'integer / smallint' }),
      );
      return false;
    }
    const field = snakeToPascal(column.name);
    const previous = names.get(field);
    if (previous) {
      const arg0 = previous === column.name ? previous : [previous, column.name].join(' / ');
      message.warning($t('dev.texts.fieldArg0IsDuplicated', { arg0 }));
      return false;
    }
    names.set(field, column.name);
  }
  for (const preset of standardColumns) {
    const column = columns.value.find((item) => item.name === preset.name);
    if (
      !column?.locked ||
      column.sqlType !== preset.sqlType ||
      column.nullable !== preset.nullable ||
      column.defaultValue !== preset.defaultValue ||
      column.comment !== preset.comment
    ) {
      message.warning($t('dev.texts.standardColumnRequired', { name: preset.name }));
      return false;
    }
  }
  return true;
}

async function handleCreateTable() {
  if (loading.value) return;
  if (!formState.tableName.trim()) {
    message.warning($t('dev.texts.enterATableName'));
    return;
  }
  if (!validIdentifier(formState.tableName.trim(), 46) || !validateColumns()) return;
  loading.value = true;
  try {
    const params: GenApi.CreateTableParams = {
      columns: columns.value.map((column) => ({
        comment: column.comment,
        defaultValue: column.defaultValue || undefined,
        // 业务主键固定为 id，DDL 函数自动将 tenant_id 放在复合主键首位。
        isPrimary: column.name === 'id',
        name: column.name,
        nullable: column.nullable,
        isMultiValue: column.sqlType === multiValueType || undefined,
        sqlType: column.sqlType === multiValueType ? 'jsonb' : column.sqlType,
      })),
      tableComment: formState.tableComment,
      tableName: formState.tableName.trim(),
    };
    const result = await createGenTableApi(params);
    message.success($t('dev.texts.tableCreatedSuccessfully'));
    emit('created', result.tableName, params.tableComment ?? '');
  } finally {
    loading.value = false;
  }
}

defineExpose({
  columns,
  formState,
  loading,
});

useFieldAccess('dev:gen');
</script>

<template>
  <div class="create-table-designer" :inert="loading">
    <a-alert
      class="mb-4"
      :message="
        $t('dev.texts.creatingANewTableWillCreateItDirectlyInTheCurrentDatabaseUsePostgresqlCo')
      "
      show-icon
      type="warning"
    />

    <a-form layout="vertical">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <a-form-item :label="$t('dev.texts.tableName')" required data-field="tableName">
          <a-input
            v-model:value="formState.tableName"
            :placeholder="$t('dev.texts.forExampleCmsArticle')"
          />
        </a-form-item>
        <a-form-item :label="$t('dev.texts.tableDescription')" data-field="tableComment">
          <a-input
            v-model:value="formState.tableComment"
            :placeholder="$t('dev.texts.forExampleArticle')"
          />
        </a-form-item>
      </div>
    </a-form>

    <div class="mb-3 flex items-center justify-between">
      <div class="font-medium">{{ $t('dev.texts.fieldList') }}</div>
      <a-space>
        <a-button :disabled="hasSort || full" @click="addSortColumn">{{
          $t('dev.texts.sortOrder')
        }}</a-button>
        <a-button
          :disabled="!missingCommon.length || columns.length + missingCommon.length > maxColumns"
          @click="addCommonColumns"
          >{{ $t('dev.texts.addCommonFields') }}</a-button
        >
        <a-button type="primary" :disabled="full" @click="addColumn">{{
          $t('dev.texts.addField')
        }}</a-button>
      </a-space>
    </div>

    <a-table
      class="create-table-designer__table"
      :columns="tableColumns"
      :data-source="columns"
      :pagination="false"
      row-key="rowId"
      size="small"
      table-layout="fixed"
    >
      <template #bodyCell="{ column, index, record }">
        <template v-if="column.dataIndex === 'name'">
          <a-input
            v-model:value="record.name"
            :disabled="record.locked"
            :placeholder="$t('dev.texts.fieldName')"
          />
        </template>
        <template v-else-if="column.dataIndex === 'sqlType'">
          <a-select
            v-model:value="record.sqlType"
            :disabled="record.locked"
            option-filter-prop="label"
            :options="sqlTypeOptions"
            show-search
          />
        </template>
        <template v-else-if="column.dataIndex === 'comment'">
          <a-input
            v-model:value="record.comment"
            :disabled="record.locked"
            :placeholder="$t('dev.texts.fieldDescription2')"
          />
        </template>
        <template v-else-if="column.dataIndex === 'isPrimary'">
          <a-checkbox :checked="record.name === 'id' || record.name === 'tenant_id'" disabled />
        </template>
        <template v-else-if="column.dataIndex === 'nullable'">
          <a-checkbox v-model:checked="record.nullable" :disabled="record.locked" />
        </template>
        <template v-else-if="column.dataIndex === 'defaultValue'">
          <a-input
            v-model:value="record.defaultValue"
            :disabled="record.locked"
            :placeholder="$t('dev.texts.defaultValue')"
          />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'removeColumn',
              label: $t('dev.texts.delete'),
              danger: true,
              disabled: record.locked,
              run: () => removeColumn(index),
            },
          ]"
        />
      </template>
    </a-table>

    <div class="mt-4 flex justify-end">
      <a-button :disabled="!canSubmit" :loading="loading" type="primary" @click="handleCreateTable">
        {{ $t('dev.texts.createAndImport') }}
      </a-button>
    </div>
  </div>
</template>

<style scoped>
.create-table-designer__table :deep(.ant-table-cell) {
  padding: 8px;
}

.create-table-designer__table :deep(.ant-input),
.create-table-designer__table :deep(.ant-select) {
  width: 100%;
}

.create-table-designer__table :deep(.ant-select-selector) {
  min-width: 0;
}
</style>
