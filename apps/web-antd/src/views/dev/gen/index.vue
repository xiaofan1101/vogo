<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import {
  deleteGenCodesApi,
  editGenCodesApi,
  executeGenCodeApi,
  type GenApi,
  getGenCodesListApi,
  getGenTableListApi,
  previewGenCodeApi,
} from '#/api/dev/gen';

import { Modal, message } from 'ant-design-vue';

import GenEdit from './edit.vue';

defineOptions({ name: 'CodeGenerator' });

// ========== 已保存配置列表 ==========
const loading = ref(false);
const dataSource = ref<GenApi.CodesItem[]>([]);
const editOpen = ref(false);
const editRecord = ref<GenApi.CodesItem | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  tableName: '',
});

const columns = [
  { dataIndex: 'tableName', title: '表名' },
  { dataIndex: 'tableComment', title: '表注释' },
  { dataIndex: 'moduleName', title: '模块名称' },
  { dataIndex: 'businessName', title: '业务名称' },
  { dataIndex: 'genTemplate', title: '生成模板' },
  { dataIndex: 'createdAt', title: '创建时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 260 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getGenCodesListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      tableName: searchForm.tableName || undefined,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.tableName = '';
  pagination.current = 1;
  loadData();
}

function handleEdit(record: GenApi.CodesItem) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: GenApi.CodesItem) {
  Modal.confirm({
    content: `确定要删除"${record.tableName}"的生成配置吗？`,
    title: '确认删除',
    async onOk() {
      await deleteGenCodesApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

function handleSuccess() {
  loadData();
}

// ========== 数据库表导入 ==========
const tableModalOpen = ref(false);
const tableLoading = ref(false);
const dbTables = ref<GenApi.TableItem[]>([]);
const tableSearchName = ref('');

const tableColumns = [
  { dataIndex: 'tableName', title: '表名' },
  { dataIndex: 'tableComment', title: '表注释' },
  { key: 'action', title: '操作', width: 120 },
];

async function openTableModal() {
  tableModalOpen.value = true;
  await loadDbTables();
}

async function loadDbTables() {
  tableLoading.value = true;
  try {
    dbTables.value = await getGenTableListApi(
      tableSearchName.value || undefined,
    );
  } finally {
    tableLoading.value = false;
  }
}

// 导入表：弹出简易表单
const importModalOpen = ref(false);
const importFormRef = ref();
const importForm = reactive({
  businessName: '',
  moduleName: '',
  tableComment: '',
  tableName: '',
});

const importRules = {
  businessName: [
    { message: '请输入业务名称', required: true, trigger: 'blur' },
  ],
  moduleName: [{ message: '请输入模块名称', required: true, trigger: 'blur' }],
};

function handleImport(record: GenApi.TableItem) {
  importForm.tableName = record.tableName;
  importForm.tableComment = record.tableComment;
  importForm.moduleName = '';
  importForm.businessName = '';
  importModalOpen.value = true;
}

async function handleImportOk() {
  try {
    await importFormRef.value?.validateFields();
    await editGenCodesApi({
      businessName: importForm.businessName,
      moduleName: importForm.moduleName,
      tableComment: importForm.tableComment,
      tableName: importForm.tableName,
    });
    message.success('导入成功');
    importModalOpen.value = false;
    tableModalOpen.value = false;
    await loadData();
  } catch {
    // 校验失败不处理
  }
}

// ========== 代码预览 ==========
const previewOpen = ref(false);
const previewLoading = ref(false);
const previewFiles = ref<GenApi.PreviewFile[]>([]);
const previewActiveKey = ref('');

async function handlePreview(record: GenApi.CodesItem) {
  previewLoading.value = true;
  previewOpen.value = true;
  try {
    const data = await previewGenCodeApi({
      comment: record.tableComment,
      module: record.moduleName,
      schema: record.schemaName,
      tableName: record.tableName,
    });
    previewFiles.value = data.files;
    previewActiveKey.value = data.files.length > 0 ? data.files[0]!.name : '';
  } finally {
    previewLoading.value = false;
  }
}

// ========== 代码生成 ==========
async function handleExecute(record: GenApi.CodesItem) {
  Modal.confirm({
    content: `确定要生成"${record.tableName}"的代码吗？`,
    title: '确认生成',
    async onOk() {
      const data = await executeGenCodeApi({
        comment: record.tableComment,
        module: record.moduleName,
        schema: record.schemaName,
        tableName: record.tableName,
      });
      Modal.success({
        content: `已生成 ${data.files.length} 个文件：\n${data.files.join('\n')}`,
        title: '生成成功',
        width: 520,
      });
    },
  });
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <!-- 搜索区域 -->
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="表名">
          <a-input
            v-model:value="searchForm.tableName"
            allow-clear
            placeholder="请输入表名"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <!-- 配置列表 -->
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">代码生成</span>
        <a-button type="primary" @click="openTableModal">
          选择数据库表
        </a-button>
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
        :scroll="{ x: 1000 }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handlePreview(record)">
              预览
            </a-button>
            <a-button size="small" type="link" @click="handleExecute(record)">
              生成
            </a-button>
            <a-button size="small" type="link" @click="handleEdit(record)">
              编辑
            </a-button>
            <a-button
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <!-- 编辑弹窗 -->
    <GenEdit
      v-model:open="editOpen"
      :record="editRecord"
      @success="handleSuccess"
    />

    <!-- 数据库表选择弹窗 -->
    <a-modal
      v-model:open="tableModalOpen"
      :footer="null"
      title="选择数据库表"
      width="700px"
    >
      <div class="mb-4">
        <a-input-search
          v-model:value="tableSearchName"
          allow-clear
          placeholder="搜索表名"
          style="width: 300px"
          @search="loadDbTables"
        />
      </div>
      <a-table
        :columns="tableColumns"
        :data-source="dbTables"
        :loading="tableLoading"
        :pagination="false"
        row-key="tableName"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleImport(record)">
              导入
            </a-button>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 导入配置表单弹窗 -->
    <a-modal
      v-model:open="importModalOpen"
      title="导入表配置"
      @ok="handleImportOk"
    >
      <a-form
        ref="importFormRef"
        :label-col="{ span: 5 }"
        :model="importForm"
        :rules="importRules"
      >
        <a-form-item label="表名">
          <a-input :value="importForm.tableName" disabled />
        </a-form-item>
        <a-form-item label="表注释">
          <a-input v-model:value="importForm.tableComment" disabled />
        </a-form-item>
        <a-form-item label="模块名称" name="moduleName">
          <a-input
            v-model:value="importForm.moduleName"
            placeholder="请输入模块名称，如 system"
          />
        </a-form-item>
        <a-form-item label="业务名称" name="businessName">
          <a-input
            v-model:value="importForm.businessName"
            placeholder="请输入业务名称，如 user"
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 代码预览弹窗 -->
    <a-modal
      v-model:open="previewOpen"
      :footer="null"
      title="代码预览"
      width="900px"
    >
      <a-spin :spinning="previewLoading">
        <a-tabs v-model:activeKey="previewActiveKey">
          <a-tab-pane
            v-for="file in previewFiles"
            :key="file.name"
            :tab="file.name"
          >
            <div class="text-xs text-gray-500 mb-2">{{ file.path }}</div>
            <pre
              class="max-h-[500px] overflow-auto rounded bg-gray-50 p-4"
            ><code class="text-sm" style="font-family: 'Courier New', Courier, monospace;">{{ file.content }}</code></pre>
          </a-tab-pane>
        </a-tabs>
      </a-spin>
    </a-modal>
  </div>
</template>
