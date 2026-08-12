<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AppConfigApi,
  deleteAppConfigApi,
  editAppConfigApi,
  getAppConfigListApi,
} from '#/api/system/app-config';

import { formatJsonConfigValue, validateJsonConfigValue } from './json-value';

defineOptions({ name: 'AppConfigTable' });

withDefaults(defineProps<Props>(), {
  title: '应用配置',
});

interface Props {
  title?: string;
}

const loading = ref(false);
const saveLoading = ref(false);
const editOpen = ref(false);
const jsonError = ref('');
const dataSource = ref<AppConfigApi.Item[]>([]);
const editForm = reactive<AppConfigApi.EditParams>({
  configKey: '',
  configValue: '',
  remark: '',
  sort: 0,
  status: 1,
  valueType: 'string',
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  configKey: '',
});

const columns = [
  { dataIndex: 'configKey', title: '配置键', width: 260 },
  { dataIndex: 'configValue', title: '配置值', ellipsis: true },
  { dataIndex: 'valueType', title: '类型', width: 100 },
  { dataIndex: 'status', title: '状态', width: 100 },
  { dataIndex: 'sort', title: '排序', width: 80 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 160 },
];

const valueTypeOptions = [
  { label: '字符串', value: 'string' },
  { label: '数字', value: 'number' },
  { label: '布尔', value: 'boolean' },
  { label: 'JSON', value: 'json' },
  { label: '文本', value: 'text' },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getAppConfigListApi({
      configKey: searchForm.configKey || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function resetEditForm(record?: AppConfigApi.Item) {
  jsonError.value = '';
  editForm.id = record?.id;
  editForm.configKey = record?.configKey ?? '';
  editForm.configValue = record?.configValue ?? '';
  editForm.valueType = record?.valueType ?? 'string';
  editForm.status = record?.status ?? 1;
  editForm.sort = record?.sort ?? 0;
  editForm.remark = record?.remark ?? '';
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.configKey = '';
  pagination.current = 1;
  loadData();
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleAdd() {
  resetEditForm();
  editOpen.value = true;
}

function handleEdit(record: AppConfigApi.Item) {
  resetEditForm(record);
  editOpen.value = true;
}

async function handleSave() {
  if (editForm.valueType === 'json') {
    const error = validateJsonConfigValue(editForm.configValue);
    if (error) {
      jsonError.value = error;
      message.error(error);
      return;
    }
  }

  saveLoading.value = true;
  try {
    await editAppConfigApi(editForm);
    message.success('保存成功');
    editOpen.value = false;
    await loadData();
  } finally {
    saveLoading.value = false;
  }
}

function clearJsonError() {
  jsonError.value = '';
}

function handleFormatJson() {
  const error = validateJsonConfigValue(editForm.configValue);
  if (error) {
    jsonError.value = error;
    return;
  }

  editForm.configValue = formatJsonConfigValue(editForm.configValue);
  jsonError.value = '';
  message.success('JSON 格式化成功');
}

function handleDelete(record: AppConfigApi.Item) {
  Modal.confirm({
    content: `确定要删除配置"${record.configKey}"吗？`,
    title: '确认删除',
    async onOk() {
      await deleteAppConfigApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="配置键">
          <a-input v-model:value="searchForm.configKey" allow-clear placeholder="请输入配置键" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ title }}</span>
        <a-button type="primary" @click="handleAdd">新增配置</a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
          showTotal: (total: number) => `共 ${total} 条`,
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'red'">
              {{ record.status === 1 ? '正常' : '停用' }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">编辑</a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">删除</a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="editOpen"
      :confirm-loading="saveLoading"
      :title="editForm.id ? '编辑配置' : '新增配置'"
      width="720px"
      @ok="handleSave"
    >
      <a-form :label-col="{ span: 5 }" :model="editForm">
        <a-form-item label="配置键" required>
          <a-input v-model:value="editForm.configKey" placeholder="请输入配置键" />
        </a-form-item>
        <a-form-item label="值类型">
          <a-select
            v-model:value="editForm.valueType"
            :options="valueTypeOptions"
            @change="clearJsonError"
          />
        </a-form-item>
        <a-form-item
          :help="jsonError || undefined"
          label="配置值"
          :validate-status="jsonError ? 'error' : undefined"
        >
          <div v-if="editForm.valueType === 'json'" class="mb-2 flex justify-end">
            <a-button size="small" @click="handleFormatJson">格式化 JSON</a-button>
          </div>
          <a-textarea
            v-model:value="editForm.configValue"
            :class="{ 'font-mono': editForm.valueType === 'json' }"
            placeholder="请输入配置值"
            :rows="editForm.valueType === 'json' ? 10 : 4"
            @update:value="clearJsonError"
          />
        </a-form-item>
        <a-form-item label="排序">
          <a-input-number v-model:value="editForm.sort" :min="0" class="w-full" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select v-model:value="editForm.status">
            <a-select-option :value="1">正常</a-select-option>
            <a-select-option :value="0">停用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="editForm.remark" :rows="3" placeholder="请输入备注" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
