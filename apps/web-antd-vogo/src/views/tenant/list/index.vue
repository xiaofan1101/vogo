<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message } from "ant-design-vue";

import { getTenantPackageListApi, type TenantPackageApi } from "#/api/tenant/package";
import {
  getTenantListApi,
  getTenantRenewRecordsApi,
  renewTenantApi,
  setTenantStatusApi,
  type TenantApi,
} from "#/api/tenant/tenant";

import TenantDetail from "../detail/index.vue";
import TenantEdit from "./edit.vue";

defineOptions({ name: "TenantManagement" });

const loading = ref(false);
const dataSource = ref<TenantApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<TenantApi.Item | undefined>();
const detailOpen = ref(false);
const detailTenantId = ref<string>();
const renewOpen = ref(false);
const renewRecord = ref<TenantApi.Item>();
const renewRecords = ref<TenantApi.RenewRecord[]>([]);
const renewForm = reactive({
  months: 12,
  remark: "",
});
const packageOptions = ref<TenantPackageApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  contactName: "",
  id: "",
  name: "",
  packageId: undefined as string | undefined,
  schemaMode: undefined as string | undefined,
  status: undefined as number | undefined,
});

const statusMap: Record<number, { color: string; text: string }> = {
  1: { color: "green", text: "启用" },
  2: { color: "red", text: "停用" },
  3: { color: "orange", text: "已过期" },
  4: { color: "gold", text: "宽限期" },
};

const columns = [
  { dataIndex: "name", title: "租户名称", width: 240 },
  { dataIndex: "packageName", title: "套餐", width: 120 },
  { dataIndex: "contactName", title: "联系人", width: 150 },
  { dataIndex: "schemaMode", title: "Schema模式", width: 110 },
  { dataIndex: "expireAt", title: "到期时间", width: 160 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 230 },
];

/** 计算剩余天数 */
function getRemainingDays(expireAt: string): number {
  return Math.ceil((new Date(expireAt).getTime() - Date.now()) / 86_400_000);
}

/** 到期时间颜色 */
function getExpireColor(expireAt: string): string {
  const days = getRemainingDays(expireAt);
  if (days < 0) return "red";
  if (days <= 7) return "orange";
  return "";
}

/** 复制租户ID */
async function handleCopyId(id: string) {
  try {
    await navigator.clipboard.writeText(id);
    message.success("已复制租户ID");
  } catch {
    message.error("复制失败");
  }
}

async function loadPackageOptions() {
  try {
    const data = await getTenantPackageListApi({ page: 1, pageSize: 1000 });
    packageOptions.value = data.items;
  } catch {
    // 忽略
  }
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getTenantListApi({
      contactName: searchForm.contactName || undefined,
      id: searchForm.id || undefined,
      name: searchForm.name || undefined,
      packageId: searchForm.packageId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      schemaMode: searchForm.schemaMode,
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
  searchForm.id = "";
  searchForm.packageId = undefined;
  searchForm.status = undefined;
  searchForm.schemaMode = undefined;
  searchForm.contactName = "";
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: TenantApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDetail(record: TenantApi.Item) {
  detailTenantId.value = record.id;
  detailOpen.value = true;
}

async function handleRenew(record: TenantApi.Item) {
  renewRecord.value = record;
  renewForm.months = 12;
  renewForm.remark = "";
  renewOpen.value = true;
  const res = await getTenantRenewRecordsApi(record.id, 1, 5);
  renewRecords.value = res.items;
}

async function handleRenewSubmit() {
  if (!renewRecord.value) return;
  await renewTenantApi(renewRecord.value.id, renewForm.months, renewForm.remark);
  message.success("续费成功");
  renewOpen.value = false;
  await loadData();
}

function handleDetailEdit(detail: any) {
  // 从详情弹窗触发编辑
  editRecord.value = detail;
  editOpen.value = true;
}

async function handleToggleStatus(record: TenantApi.Item) {
  const newStatus = record.status === 1 ? 2 : 1;
  const label = newStatus === 1 ? "启用" : "停用";
  try {
    await setTenantStatusApi(record.id, newStatus);
    record.status = newStatus;
    message.success(`${label}成功`);
  } catch {
    // 恢复原状态
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadPackageOptions();
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="租户名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入租户名称" />
        </a-form-item>
        <a-form-item label="租户ID">
          <a-input v-model:value="searchForm.id" allow-clear placeholder="请输入租户ID" />
        </a-form-item>
        <a-form-item label="套餐">
          <a-select
            v-model:value="searchForm.packageId"
            :style="{ width: '160px' }"
            allow-clear
            placeholder="请选择套餐"
          >
            <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
              {{ pkg.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="2">停用</a-select-option>
            <a-select-option :value="3">已过期</a-select-option>
            <a-select-option :value="4">宽限期</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="Schema模式">
          <a-select
            v-model:value="searchForm.schemaMode"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option value="shared">共享</a-select-option>
            <a-select-option value="isolated">独立</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="联系人">
          <a-input v-model:value="searchForm.contactName" allow-clear placeholder="请输入联系人" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">租户管理</span>
        <a-button v-access:code="'tenant:edit'" type="primary" @click="handleAdd">
          新增租户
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
        :scroll="{ x: 1200 }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <!-- 租户名称（多行展示） -->
          <template v-if="column.dataIndex === 'name'">
            <div>
              <div class="font-medium">{{ record.name }}</div>
              <div class="text-xs text-gray-400">
                {{ record.domain || "\u2014" }}
              </div>
              <div class="flex items-center gap-1 text-xs text-gray-400">
                <span class="font-mono">{{ record.id }}</span>
                <a-button size="small" type="link" @click.stop="handleCopyId(record.id)">
                  复制
                </a-button>
              </div>
            </div>
          </template>

          <!-- 套餐 -->
          <template v-if="column.dataIndex === 'packageName'">
            <a-tag color="blue">{{ record.packageName }}</a-tag>
          </template>

          <!-- 联系人 -->
          <template v-if="column.dataIndex === 'contactName'">
            <div>{{ record.contactName }}</div>
            <div v-if="record.contactPhone" class="text-xs text-gray-400">
              {{ record.contactPhone }}
            </div>
          </template>

          <!-- Schema模式 -->
          <template v-if="column.dataIndex === 'schemaMode'">
            <a-tag :color="record.schemaMode === 'shared' ? 'blue' : 'orange'">
              {{ record.schemaMode === "shared" ? "共享" : "独立" }}
            </a-tag>
          </template>

          <!-- 到期时间 -->
          <template v-if="column.dataIndex === 'expireAt'">
            <span :style="{ color: getExpireColor(record.expireAt) }">
              {{ record.expireAt }}
            </span>
            <div v-if="getRemainingDays(record.expireAt) <= 7" class="text-xs">
              <span v-if="getRemainingDays(record.expireAt) < 0" class="text-red-500">
                已过期 {{ Math.abs(getRemainingDays(record.expireAt)) }} 天
              </span>
              <span v-else class="text-orange-500">
                剩余 {{ getRemainingDays(record.expireAt) }} 天
              </span>
            </div>
          </template>

          <!-- 状态 -->
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="statusMap[record.status as number]?.color">
              {{ statusMap[record.status as number]?.text }}
            </a-tag>
          </template>

          <!-- 操作 -->
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleDetail(record)"> 详情 </a-button>
            <a-button
              v-access:code="'tenant:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              编辑
            </a-button>
            <a-button
              v-access:code="'tenant:renew'"
              size="small"
              type="link"
              @click="handleRenew(record)"
            >
              续费
            </a-button>
            <a-button
              v-access:code="'tenant:status'"
              :danger="record.status === 1"
              size="small"
              type="link"
              @click="handleToggleStatus(record)"
            >
              {{ record.status === 1 ? "停用" : "启用" }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <TenantEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <TenantDetail
      v-model:open="detailOpen"
      :tenant-id="detailTenantId"
      @edit="handleDetailEdit"
      @status-change="loadData"
    />
    <a-modal v-model:open="renewOpen" title="租户续费" @ok="handleRenewSubmit">
      <a-form :label-col="{ span: 5 }">
        <a-form-item label="租户">
          <a-input :value="renewRecord?.name" disabled />
        </a-form-item>
        <a-form-item label="续费月数" required>
          <a-input-number v-model:value="renewForm.months" :min="1" style="width: 100%" />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="renewForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
      <a-divider>最近续费记录</a-divider>
      <a-table
        :columns="[
          { dataIndex: 'months', title: '月数', width: 80 },
          { dataIndex: 'oldExpireAt', title: '原到期' },
          { dataIndex: 'newExpireAt', title: '新到期' },
          { dataIndex: 'createdAt', title: '时间' },
        ]"
        :data-source="renewRecords"
        :pagination="false"
        row-key="id"
        size="small"
      />
    </a-modal>
  </div>
</template>
