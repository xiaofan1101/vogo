<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message } from "ant-design-vue";

import { createGenTableApi, type GenApi, getGenSchemaListApi } from "#/api/dev/gen";

defineOptions({ name: "CreateTableDesigner" });

const emit = defineEmits<{
  created: [tableName: string, schemaName: string];
}>();

interface DesignerColumn {
  comment: string;
  defaultValue?: string;
  isPrimary: boolean;
  name: string;
  nullable: boolean;
  sqlType: string;
}

const formState = reactive({
  schemaName: "shared",
  tableComment: "",
  tableName: "",
});

const loading = ref(false);
const schemaLoading = ref(false);
const schemaOptions = ref<GenApi.SchemaItem[]>([]);
const publicColumnPresets: DesignerColumn[] = [
  { comment: "主键", isPrimary: true, name: "id", nullable: false, sqlType: "bigint" },
  {
    comment: "租户ID",
    defaultValue: "'default'",
    isPrimary: false,
    name: "tenant_id",
    nullable: false,
    sqlType: "varchar(32)",
  },
  {
    comment: "状态",
    defaultValue: "1",
    isPrimary: false,
    name: "status",
    nullable: true,
    sqlType: "smallint",
  },
  {
    comment: "排序",
    defaultValue: "0",
    isPrimary: false,
    name: "sort",
    nullable: true,
    sqlType: "integer",
  },
  { comment: "备注", isPrimary: false, name: "remark", nullable: true, sqlType: "text" },
  { comment: "创建人", isPrimary: false, name: "created_by", nullable: true, sqlType: "bigint" },
  { comment: "更新人", isPrimary: false, name: "updated_by", nullable: true, sqlType: "bigint" },
  { comment: "删除人", isPrimary: false, name: "deleted_by", nullable: true, sqlType: "bigint" },
  {
    comment: "创建时间",
    defaultValue: "NOW()",
    isPrimary: false,
    name: "created_at",
    nullable: true,
    sqlType: "timestamptz",
  },
  {
    comment: "更新时间",
    defaultValue: "NOW()",
    isPrimary: false,
    name: "updated_at",
    nullable: true,
    sqlType: "timestamptz",
  },
  {
    comment: "删除时间",
    isPrimary: false,
    name: "deleted_at",
    nullable: true,
    sqlType: "timestamptz",
  },
];
const columns = ref<DesignerColumn[]>([
  ...publicColumnPresets.map((item) => ({ ...item })),
  { comment: "名称", isPrimary: false, name: "name", nullable: false, sqlType: "varchar(128)" },
]);

const tableColumns = [
  { dataIndex: "name", title: "字段名", width: "18%" },
  { dataIndex: "sqlType", title: "字段类型", width: "17%" },
  { dataIndex: "comment", title: "字段说明", width: "20%" },
  { align: "center" as const, dataIndex: "isPrimary", title: "主键", width: "7%" },
  { align: "center" as const, dataIndex: "nullable", title: "可空", width: "7%" },
  { dataIndex: "defaultValue", title: "默认值", width: "20%" },
  { align: "center" as const, key: "action", title: "操作", width: "11%" },
];

const sqlTypeOptions = [
  "bigserial",
  "bigint",
  "integer",
  "smallint",
  "boolean",
  "varchar(64)",
  "varchar(128)",
  "varchar(255)",
  "text",
  "numeric(12,2)",
  "timestamp",
  "date",
  "jsonb",
  "timestamptz",
].map((value) => ({ label: value, value }));

const canSubmit = computed(() => formState.tableName.trim() && columns.value.length > 0);
const schemaSelectOptions = computed(() =>
  schemaOptions.value.map((item) => ({
    label: item.schemaName,
    value: item.schemaName,
  })),
);

async function loadSchemas() {
  schemaLoading.value = true;
  try {
    schemaOptions.value = await getGenSchemaListApi();
  } finally {
    schemaLoading.value = false;
  }
}

function addColumn() {
  columns.value.push({
    comment: "新字段",
    isPrimary: false,
    name: `field_${columns.value.length + 1}`,
    nullable: true,
    sqlType: "varchar(128)",
  });
}

function addCommonColumns() {
  const usedNames = new Set(columns.value.map((item) => item.name));
  columns.value.push(
    ...publicColumnPresets.filter((item) => !usedNames.has(item.name)).map((item) => ({ ...item })),
  );
}

function removeColumn(index: number) {
  columns.value.splice(index, 1);
}

function validateColumns() {
  const names = new Set<string>();
  for (const column of columns.value) {
    if (!column.name || !column.sqlType) {
      message.warning("字段名和字段类型不能为空");
      return false;
    }
    if (names.has(column.name)) {
      message.warning(`字段 ${column.name} 重复`);
      return false;
    }
    names.add(column.name);
  }
  return true;
}

async function handleCreateTable() {
  if (!formState.tableName.trim()) {
    message.warning("请输入表名");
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
      schemaName: formState.schemaName || "shared",
      tableComment: formState.tableComment,
      tableName: formState.tableName,
    };
    const result = await createGenTableApi(params);
    message.success("建表成功");
    emit("created", result.tableName, formState.schemaName || "shared");
  } finally {
    loading.value = false;
  }
}

defineExpose({
  columns,
  formState,
});

onMounted(() => {
  loadSchemas();
});
</script>

<template>
  <div class="create-table-designer">
    <a-alert
      class="mb-4"
      message="从零建表会直接在当前数据库中创建表，字段类型请使用 PostgreSQL 兼容类型。"
      show-icon
      type="warning"
    />

    <a-form layout="vertical">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-3">
        <a-form-item label="Schema" required>
          <a-auto-complete
            v-model:value="formState.schemaName"
            :options="schemaSelectOptions"
            :placeholder="schemaLoading ? '正在读取 Schema...' : '选择或输入 Schema'"
          />
        </a-form-item>
        <a-form-item label="表名" required>
          <a-input v-model:value="formState.tableName" placeholder="如 cms_article" />
        </a-form-item>
        <a-form-item label="表说明">
          <a-input v-model:value="formState.tableComment" placeholder="如 文章" />
        </a-form-item>
      </div>
    </a-form>

    <div class="mb-3 flex items-center justify-between">
      <div class="font-medium">字段列表</div>
      <a-space>
        <a-button @click="addCommonColumns">补齐公共字段</a-button>
        <a-button type="primary" @click="addColumn">添加字段</a-button>
      </a-space>
    </div>

    <a-table
      class="create-table-designer__table"
      :columns="tableColumns"
      :data-source="columns"
      :pagination="false"
      row-key="name"
      size="small"
    >
      <template #bodyCell="{ column, index, record }">
        <template v-if="column.dataIndex === 'name'">
          <a-input v-model:value="record.name" placeholder="字段名" />
        </template>
        <template v-else-if="column.dataIndex === 'sqlType'">
          <a-select v-model:value="record.sqlType" :options="sqlTypeOptions" show-search />
        </template>
        <template v-else-if="column.dataIndex === 'comment'">
          <a-input v-model:value="record.comment" placeholder="字段说明" />
        </template>
        <template v-else-if="column.dataIndex === 'isPrimary'">
          <a-checkbox v-model:checked="record.isPrimary" />
        </template>
        <template v-else-if="column.dataIndex === 'nullable'">
          <a-checkbox v-model:checked="record.nullable" :disabled="record.isPrimary" />
        </template>
        <template v-else-if="column.dataIndex === 'defaultValue'">
          <a-input v-model:value="record.defaultValue" placeholder="默认值" />
        </template>
        <template v-else-if="column.key === 'action'">
          <a-button danger size="small" type="link" @click="removeColumn(index)">删除</a-button>
        </template>
      </template>
    </a-table>

    <div class="mt-4 flex justify-end">
      <a-button :disabled="!canSubmit" :loading="loading" type="primary" @click="handleCreateTable">
        创建并导入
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
