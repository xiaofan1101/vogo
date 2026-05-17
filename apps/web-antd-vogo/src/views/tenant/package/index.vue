<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteTenantPackageApi,
  getTenantPackageListApi,
  previewTenantPackageSyncApi,
  setTenantPackageStatusApi,
  syncTenantPackageApi,
  type TenantPackageApi,
} from "#/api/tenant/package";

import PackageEdit from "./edit.vue";

defineOptions({ name: "TenantPackageManagement" });

const loading = ref(false);
const dataSource = ref<TenantPackageApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<TenantPackageApi.Item | undefined>();
const syncPreviewOpen = ref(false);
const syncPreview = ref<TenantPackageApi.SyncPreview>();
const syncRecord = ref<TenantPackageApi.Item>();
const removeMissing = ref(false);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: "",
  code: "",
  status: undefined as number | undefined,
});

const columns = [
  { dataIndex: "name", title: "套餐名称" },
  { dataIndex: "code", title: "套餐编码" },
  { dataIndex: "maxUsers", title: "最大用户数", width: 110 },
  { dataIndex: "maxStorage", title: "最大存储", width: 120 },
  { dataIndex: "maxApps", title: "最大应用数", width: 110 },
  { dataIndex: "monthlyPriceCents", title: "单月价格", width: 110 },
  { dataIndex: "tenantCount", title: "关联租户数", width: 110 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 230 },
];

/** 格式化存储大小 */
function formatStorage(mb: number): string {
  if (mb === 0) return "不限";
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
  return `${mb} MB`;
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getTenantPackageListApi({
      name: searchForm.name || undefined,
      code: searchForm.code || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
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
  searchForm.code = "";
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: TenantPackageApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

async function handleSyncPreview(record: TenantPackageApi.Item) {
  syncRecord.value = record;
  removeMissing.value = false;
  syncPreview.value = await previewTenantPackageSyncApi(record.id);
  syncPreviewOpen.value = true;
}

async function handleSyncSubmit() {
  if (!syncRecord.value) return;
  const res = await syncTenantPackageApi(syncRecord.value.id, removeMissing.value);
  message.success(`已同步 ${res.tenantCount} 个租户`);
  syncPreviewOpen.value = false;
  await loadData();
}

function handleDelete(record: TenantPackageApi.Item) {
  Modal.confirm({
    content: `确定要删除套餐"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteTenantPackageApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

async function handleStatusChange(record: TenantPackageApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setTenantPackageStatusApi(record.id, status);
    record.status = status;
    message.success("操作成功");
  } catch {
    // 恢复原状态
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="套餐名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入套餐名称" />
        </a-form-item>
        <a-form-item label="套餐编码">
          <a-input v-model:value="searchForm.code" allow-clear placeholder="请输入套餐编码" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option :value="1">正常</a-select-option>
            <a-select-option :value="2">停用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">套餐管理</span>
        <a-button v-access:code="'tenant:package:edit'" type="primary" @click="handleAdd">
          新增套餐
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
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'maxUsers'">
            {{ record.maxUsers === 0 ? "不限" : record.maxUsers }}
          </template>
          <template v-if="column.dataIndex === 'maxStorage'">
            {{ formatStorage(record.maxStorage) }}
          </template>
          <template v-if="column.dataIndex === 'maxApps'">
            {{ record.maxApps === 0 ? "不限" : record.maxApps }}
          </template>
          <template v-if="column.dataIndex === 'monthlyPriceCents'">
            ¥{{ (record.monthlyPriceCents / 100).toFixed(2) }}
          </template>
          <template v-if="column.dataIndex === 'status'">
            <a-switch
              v-access:code="'tenant:package:status'"
              :checked="record.status === 1"
              checked-children="正常"
              un-checked-children="停用"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'tenant:package:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              编辑
            </a-button>
            <a-button
              v-access:code="'tenant:package:sync-preview'"
              size="small"
              type="link"
              @click="handleSyncPreview(record)"
            >
              同步
            </a-button>
            <a-button
              v-access:code="'tenant:package:delete'"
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

    <PackageEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <a-modal v-model:open="syncPreviewOpen" title="同步套餐权限">
      <a-descriptions :column="1" bordered size="small">
        <a-descriptions-item label="套餐">{{ syncRecord?.name }}</a-descriptions-item>
        <a-descriptions-item label="套餐版本">
          {{ syncPreview?.packageVersion }}
        </a-descriptions-item>
        <a-descriptions-item label="关联租户">
          {{ syncPreview?.tenantCount }} 个
        </a-descriptions-item>
        <a-descriptions-item label="套餐菜单">
          {{ syncPreview?.menuCount }} 项
        </a-descriptions-item>
      </a-descriptions>
      <a-checkbox v-model:checked="removeMissing" class="mt-4">
        同步时移除租户中不再属于套餐的默认菜单
      </a-checkbox>
      <template #footer>
        <a-button @click="syncPreviewOpen = false">取消</a-button>
        <a-button v-access:code="'tenant:package:sync'" type="primary" @click="handleSyncSubmit">
          确定
        </a-button>
      </template>
    </a-modal>
  </div>
</template>
