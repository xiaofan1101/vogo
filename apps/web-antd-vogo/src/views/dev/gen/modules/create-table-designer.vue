<script lang="ts" setup>
import type { GenApi } from '#/api/dev/gen';

import { computed, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { createGenTableApi } from '#/api/dev/gen';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';

defineOptions({ name: 'CreateTableDesigner' });

const emit = defineEmits<{
  created: [tableName: string, tableComment: string];
}>();

interface DesignerColumn {
  comment: string;
  defaultValue?: string;
  isPrimary: boolean;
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
const tenantIsolationColumnName = 'tenant_id';
const publicColumnPresets: DesignerColumn[] = [
  {
    comment: $t('dev.texts.primaryKey'),
    isPrimary: true,
    name: 'id',
    nullable: false,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.tenantId'),
    isPrimary: false,
    locked: true,
    name: 'tenant_id',
    nullable: false,
    sqlType: 'varchar(32)',
  },
  {
    comment: $t('dev.texts.status'),
    defaultValue: '1',
    isPrimary: false,
    name: 'status',
    nullable: true,
    sqlType: 'smallint',
  },
  {
    comment: $t('dev.texts.remarks'),
    isPrimary: false,
    name: 'remark',
    nullable: true,
    sqlType: 'text',
  },
  {
    comment: $t('dev.texts.createdBy'),
    isPrimary: false,
    name: 'created_by',
    nullable: true,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.updatedBy'),
    isPrimary: false,
    name: 'updated_by',
    nullable: true,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.deletedBy'),
    isPrimary: false,
    name: 'deleted_by',
    nullable: true,
    sqlType: 'bigint',
  },
  {
    comment: $t('dev.texts.createdAt'),
    defaultValue: 'NOW()',
    isPrimary: false,
    name: 'created_at',
    nullable: false,
    sqlType: 'timestamptz',
  },
  {
    comment: $t('dev.texts.updatedAt'),
    defaultValue: 'NOW()',
    isPrimary: false,
    name: 'updated_at',
    nullable: true,
    sqlType: 'timestamptz',
  },
  {
    comment: $t('dev.texts.deletedAt'),
    isPrimary: false,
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
    isPrimary: false,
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

const sqlTypeOptions = [
  'bigserial',
  'bigint',
  'integer',
  'smallint',
  'boolean',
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

const canSubmit = computed(() => formState.tableName.trim() && columns.value.length > 0);

const usedNames = computed(() => new Set(columns.value.map((column) => column.name.trim())));
const hasSort = computed(() => usedNames.value.has('sort'));

function addSortColumn() {
  if (hasSort.value) return;
  columns.value.push(
    columnRow({
      comment: $t('dev.texts.sortOrder'),
      defaultValue: '0',
      isPrimary: false,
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
      isPrimary: false,
      name: `field_${suffix}`,
      nullable: true,
      sqlType: 'varchar(128)',
    }),
  );
}

function addCommonColumns() {
  columns.value.push(
    ...publicColumnPresets
      .filter((item) => !usedNames.value.has(item.name))
      .map((item) => columnRow(item)),
  );
}

function isTenantIsolationColumn(column: DesignerColumn) {
  return column.locked === true;
}

function removeColumn(index: number) {
  const column = columns.value[index];
  if (column && isTenantIsolationColumn(column)) {
    message.warning($t('dev.texts.tenantIsolationFieldCannotBeRemoved'));
    return;
  }
  columns.value.splice(index, 1);
}

function validateColumns() {
  const names = new Set<string>();
  for (const column of columns.value) {
    column.name = column.name.trim();
    if (!column.name || !column.sqlType) {
      message.warning($t('dev.texts.fieldNameAndFieldTypeAreRequired'));
      return false;
    }
    if (names.has(column.name)) {
      message.warning($t('dev.texts.fieldArg0IsDuplicated', { arg0: column.name }));
      return false;
    }
    names.add(column.name);
  }
  const tenantColumn = columns.value.find(isTenantIsolationColumn);
  if (
    !tenantColumn ||
    tenantColumn.name !== tenantIsolationColumnName ||
    tenantColumn.sqlType.toLowerCase() !== 'varchar(32)' ||
    tenantColumn.nullable ||
    tenantColumn.isPrimary
  ) {
    message.warning($t('dev.texts.tenantIsolationFieldIsRequired'));
    return false;
  }
  return true;
}

async function handleCreateTable() {
  if (loading.value) return;
  if (!formState.tableName.trim()) {
    message.warning($t('dev.texts.enterATableName'));
    return;
  }
  if (!validateColumns()) return;
  loading.value = true;
  try {
    const params: GenApi.CreateTableParams = {
      columns: columns.value.map((column) => ({
        comment: column.comment,
        defaultValue: column.defaultValue || undefined,
        isPrimary: column.isPrimary,
        name: column.name,
        nullable: column.nullable,
        sqlType: column.sqlType,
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
        <a-button :disabled="hasSort" @click="addSortColumn">{{
          $t('dev.texts.sortOrder')
        }}</a-button>
        <a-button @click="addCommonColumns">{{ $t('dev.texts.addCommonFields') }}</a-button>
        <a-button type="primary" @click="addColumn">{{ $t('dev.texts.addField') }}</a-button>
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
            :disabled="isTenantIsolationColumn(record)"
            :placeholder="$t('dev.texts.fieldName')"
          />
        </template>
        <template v-else-if="column.dataIndex === 'sqlType'">
          <a-select
            v-model:value="record.sqlType"
            :disabled="isTenantIsolationColumn(record)"
            :options="sqlTypeOptions"
            show-search
          />
        </template>
        <template v-else-if="column.dataIndex === 'comment'">
          <a-input
            v-model:value="record.comment"
            :placeholder="$t('dev.texts.fieldDescription2')"
          />
        </template>
        <template v-else-if="column.dataIndex === 'isPrimary'">
          <a-checkbox
            v-model:checked="record.isPrimary"
            :disabled="isTenantIsolationColumn(record)"
          />
        </template>
        <template v-else-if="column.dataIndex === 'nullable'">
          <a-checkbox
            v-model:checked="record.nullable"
            :disabled="record.isPrimary || isTenantIsolationColumn(record)"
          />
        </template>
        <template v-else-if="column.dataIndex === 'defaultValue'">
          <a-input
            v-model:value="record.defaultValue"
            :disabled="isTenantIsolationColumn(record)"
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
              disabled: isTenantIsolationColumn(record),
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
