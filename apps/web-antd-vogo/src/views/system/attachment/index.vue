<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type AttachmentApi,
  deleteAttachmentApi,
  getAttachmentListApi,
  signAttachmentUrlApi,
  uploadAttachmentApi,
} from "#/api/system/attachment";

defineOptions({ name: "AttachmentManagement" });

const loading = ref(false);
const uploading = ref(false);
const dataSource = ref<AttachmentApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: "",
  ext: "",
  driver: "",
});

const columns = [
  { dataIndex: "name", title: "文件名称" },
  { dataIndex: "ext", title: "文件类型", width: 100 },
  { dataIndex: "size", title: "文件大小", width: 120 },
  { dataIndex: "driver", title: "存储方式", width: 100 },
  { dataIndex: "mimeType", title: "MIME类型", width: 180 },
  { dataIndex: "createdAt", title: "上传时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 150 },
];

/** 格式化文件大小 */
function formatSize(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(2)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(2)} MB`;
  return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getAttachmentListApi({
      driver: searchForm.driver || undefined,
      ext: searchForm.ext || undefined,
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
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
  searchForm.name = "";
  searchForm.ext = "";
  searchForm.driver = "";
  pagination.current = 1;
  loadData();
}

function handleDelete(record: AttachmentApi.Item) {
  Modal.confirm({
    content: `确定要删除文件"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteAttachmentApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

async function handleOpen(record: AttachmentApi.Item) {
  const data = await signAttachmentUrlApi(record.id);
  globalThis.open(data.url, "_blank", "noopener,noreferrer");
}

async function handleUpload(options: any) {
  const { file, onError, onSuccess } = options;
  uploading.value = true;
  try {
    await uploadAttachmentApi(file as File);
    message.success("上传成功");
    onSuccess?.({});
    await loadData();
  } catch (error) {
    onError?.(error);
  } finally {
    uploading.value = false;
  }
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="文件名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入文件名称" />
        </a-form-item>
        <a-form-item label="文件类型">
          <a-input v-model:value="searchForm.ext" allow-clear placeholder="请输入文件类型" />
        </a-form-item>
        <a-form-item label="存储方式">
          <a-input v-model:value="searchForm.driver" allow-clear placeholder="请输入存储方式" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">文件管理</span>
        <a-upload :custom-request="handleUpload" :show-upload-list="false">
          <a-button v-access:code="'system:attachment:upload'" :loading="uploading" type="primary">
            上传文件
          </a-button>
        </a-upload>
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
          <template v-if="column.dataIndex === 'size'">
            {{ formatSize(record.size) }}
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'system:attachment:list'"
              size="small"
              type="link"
              @click="handleOpen(record)"
            >
              打开
            </a-button>
            <a-button
              v-access:code="'system:attachment:delete'"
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
  </div>
</template>
