<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteSecurityBlockIpApi,
  editSecurityBlockIpApi,
  getSecurityBlockIpListApi,
  getSecurityEventListApi,
  getSecurityStatsApi,
  type SecurityApi,
  setSecurityEventStatusApi,
  unlockSecurityAccountApi,
} from "#/api/strategy/security";

defineOptions({ name: "SecurityDetection" });

const activeTab = ref("event");
const eventLoading = ref(false);
const blockLoading = ref(false);
const blockEditOpen = ref(false);
const unlockOpen = ref(false);
const eventSource = ref<SecurityApi.EventItem[]>([]);
const blockSource = ref<SecurityApi.BlockIpItem[]>([]);
const stats = ref<SecurityApi.Stats>({
  attackTrend: [],
  blockedIps: 0,
  highRiskEvents: 0,
  lockedAccounts: 0,
  openEvents: 0,
});

const eventPagination = reactive({ current: 1, pageSize: 10, total: 0 });
const blockPagination = reactive({ current: 1, pageSize: 10, total: 0 });
const eventSearch = reactive({
  attackType: "",
  riskLevel: "",
  sourceIp: "",
  status: "open",
  username: "",
});
const blockSearch = reactive({ ip: "", status: undefined as number | undefined });
const blockForm = reactive<Partial<SecurityApi.BlockIpItem>>({
  ip: "",
  reason: "",
  source: "manual",
  status: 1,
});
const unlockForm = reactive({ userId: undefined as string | undefined, username: "" });

const eventColumns = [
  { dataIndex: "attackType", title: "攻击类型", width: 160 },
  { dataIndex: "riskLevel", title: "风险等级", width: 110 },
  { dataIndex: "riskScore", title: "风险分", width: 90 },
  { dataIndex: "sourceIp", title: "来源IP", width: 140 },
  { dataIndex: "username", title: "账号", width: 120 },
  { dataIndex: "path", title: "请求路径", ellipsis: true },
  { dataIndex: "status", title: "处置状态", width: 110 },
  { dataIndex: "createdAt", title: "发生时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 120 },
];

const blockColumns = [
  { dataIndex: "ip", title: "IP", width: 160 },
  { dataIndex: "reason", title: "原因", ellipsis: true },
  { dataIndex: "source", title: "来源", width: 100 },
  { dataIndex: "expiresAt", title: "过期时间", width: 180 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 150 },
];

async function loadStats() {
  stats.value = await getSecurityStatsApi(7);
}

async function loadEvents() {
  eventLoading.value = true;
  try {
    const data = await getSecurityEventListApi({
      ...eventSearch,
      page: eventPagination.current,
      pageSize: eventPagination.pageSize,
    });
    eventSource.value = data.items;
    eventPagination.total = data.total;
  } finally {
    eventLoading.value = false;
  }
}

async function loadBlocks() {
  blockLoading.value = true;
  try {
    const data = await getSecurityBlockIpListApi({
      ...blockSearch,
      page: blockPagination.current,
      pageSize: blockPagination.pageSize,
    });
    blockSource.value = data.items;
    blockPagination.total = data.total;
  } finally {
    blockLoading.value = false;
  }
}

function handleEventSearch() {
  eventPagination.current = 1;
  loadEvents();
}

function handleBlockSearch() {
  blockPagination.current = 1;
  loadBlocks();
}

function handleBlockAdd() {
  Object.assign(blockForm, {
    expiresAt: "",
    id: undefined,
    ip: "",
    reason: "",
    source: "manual",
    status: 1,
  });
  blockEditOpen.value = true;
}

function handleBlockEdit(record: SecurityApi.BlockIpItem) {
  Object.assign(blockForm, record);
  blockEditOpen.value = true;
}

async function handleBlockSubmit() {
  await editSecurityBlockIpApi(blockForm);
  message.success("操作成功");
  blockEditOpen.value = false;
  await Promise.all([loadBlocks(), loadStats()]);
}

function handleBlockDelete(record: SecurityApi.BlockIpItem) {
  Modal.confirm({
    content: `确定要删除 IP "${record.ip}" 的封禁吗？`,
    title: "确认删除",
    async onOk() {
      await deleteSecurityBlockIpApi([record.id]);
      message.success("操作成功");
      await Promise.all([loadBlocks(), loadStats()]);
    },
  });
}

async function handleEventStatus(record: SecurityApi.EventItem, status: string) {
  await setSecurityEventStatusApi(record.id, status);
  message.success("操作成功");
  await Promise.all([loadEvents(), loadStats()]);
}

function handleUnlockOpen() {
  Object.assign(unlockForm, { userId: undefined, username: "" });
  unlockOpen.value = true;
}

async function handleUnlockSubmit() {
  await unlockSecurityAccountApi(unlockForm);
  message.success("操作成功");
  unlockOpen.value = false;
  await loadStats();
}

function handleEventTableChange(pag: any) {
  eventPagination.current = pag.current;
  eventPagination.pageSize = pag.pageSize;
  loadEvents();
}

function handleBlockTableChange(pag: any) {
  blockPagination.current = pag.current;
  blockPagination.pageSize = pag.pageSize;
  loadBlocks();
}

onMounted(async () => {
  await Promise.all([loadStats(), loadEvents(), loadBlocks()]);
});
</script>

<template>
  <div class="p-4">
    <a-row :gutter="16" class="mb-4">
      <a-col :span="6">
        <a-card>
          <a-statistic :value="stats.openEvents" title="待处理事件" />
        </a-card>
      </a-col>
      <a-col :span="6">
        <a-card>
          <a-statistic :value="stats.highRiskEvents" title="高危事件" />
        </a-card>
      </a-col>
      <a-col :span="6">
        <a-card>
          <a-statistic :value="stats.blockedIps" title="IP封禁" />
        </a-card>
      </a-col>
      <a-col :span="6">
        <a-card>
          <a-statistic :value="stats.lockedAccounts" title="账号锁定" />
        </a-card>
      </a-col>
    </a-row>

    <a-card class="mb-4" title="攻击趋势">
      <div class="grid grid-cols-4 gap-3">
        <a-tag
          v-for="item in stats.attackTrend"
          :key="`${item.date}-${item.attackType}`"
          color="red"
        >
          {{ item.date }} {{ item.attackType }}：{{ item.count }}
        </a-tag>
        <a-empty v-if="stats.attackTrend.length === 0" description="暂无趋势数据" />
      </div>
    </a-card>

    <a-card>
      <a-tabs v-model:active-key="activeTab">
        <a-tab-pane key="event" tab="安全事件">
          <a-form class="mb-4" layout="inline">
            <a-form-item label="攻击类型">
              <a-input
                v-model:value="eventSearch.attackType"
                allow-clear
                placeholder="如 sql_injection_probe"
              />
            </a-form-item>
            <a-form-item label="风险等级">
              <a-select
                v-model:value="eventSearch.riskLevel"
                :style="{ width: '130px' }"
                allow-clear
                placeholder="全部"
              >
                <a-select-option value="high">high</a-select-option>
                <a-select-option value="medium">medium</a-select-option>
                <a-select-option value="low">low</a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item label="状态">
              <a-select v-model:value="eventSearch.status" :style="{ width: '130px' }" allow-clear>
                <a-select-option value="open">open</a-select-option>
                <a-select-option value="handled">handled</a-select-option>
                <a-select-option value="ignored">ignored</a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item label="IP">
              <a-input v-model:value="eventSearch.sourceIp" allow-clear placeholder="来源IP" />
            </a-form-item>
            <a-form-item>
              <a-button type="primary" @click="handleEventSearch">搜索</a-button>
            </a-form-item>
          </a-form>

          <a-table
            :columns="eventColumns"
            :data-source="eventSource"
            :loading="eventLoading"
            :pagination="{
              current: eventPagination.current,
              pageSize: eventPagination.pageSize,
              total: eventPagination.total,
              showSizeChanger: true,
              showTotal: (total: number) => `共 ${total} 条`,
            }"
            row-key="id"
            size="middle"
            @change="handleEventTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'riskLevel'">
                <a-tag :color="record.riskLevel === 'high' ? 'red' : 'orange'">
                  {{ record.riskLevel }}
                </a-tag>
              </template>
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="record.status === 'open' ? 'blue' : 'green'">
                  {{ record.status }}
                </a-tag>
              </template>
              <template v-if="column.key === 'action'">
                <a-button size="small" type="link" @click="handleEventStatus(record, 'handled')">
                  已处理
                </a-button>
                <a-button size="small" type="link" @click="handleEventStatus(record, 'ignored')">
                  忽略
                </a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="block" tab="IP封禁">
          <div class="mb-4 flex items-center justify-between">
            <a-form layout="inline">
              <a-form-item label="IP">
                <a-input v-model:value="blockSearch.ip" allow-clear placeholder="请输入IP" />
              </a-form-item>
              <a-form-item>
                <a-button type="primary" @click="handleBlockSearch">搜索</a-button>
              </a-form-item>
            </a-form>
            <div>
              <a-button class="mr-2" @click="handleUnlockOpen">账号解锁</a-button>
              <a-button type="primary" @click="handleBlockAdd">新增封禁</a-button>
            </div>
          </div>
          <a-table
            :columns="blockColumns"
            :data-source="blockSource"
            :loading="blockLoading"
            :pagination="{
              current: blockPagination.current,
              pageSize: blockPagination.pageSize,
              total: blockPagination.total,
              showSizeChanger: true,
              showTotal: (total: number) => `共 ${total} 条`,
            }"
            row-key="id"
            size="middle"
            @change="handleBlockTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="record.status === 1 ? 'red' : 'default'">
                  {{ record.status === 1 ? "封禁中" : "停用" }}
                </a-tag>
              </template>
              <template v-if="column.key === 'action'">
                <a-button size="small" type="link" @click="handleBlockEdit(record)">编辑</a-button>
                <a-button danger size="small" type="link" @click="handleBlockDelete(record)">
                  删除
                </a-button>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </a-card>

    <a-modal v-model:open="blockEditOpen" title="IP封禁" width="560px" @ok="handleBlockSubmit">
      <a-form :label-col="{ span: 5 }" :model="blockForm">
        <a-form-item label="IP" required>
          <a-input v-model:value="blockForm.ip" placeholder="如 10.1.2.3" />
        </a-form-item>
        <a-form-item label="原因">
          <a-input v-model:value="blockForm.reason" placeholder="封禁原因" />
        </a-form-item>
        <a-form-item label="过期时间">
          <a-input
            v-model:value="blockForm.expiresAt"
            placeholder="YYYY-MM-DD HH:mm:ss，空为永久"
          />
        </a-form-item>
        <a-form-item label="状态">
          <a-switch
            :checked="blockForm.status === 1"
            checked-children="启用"
            un-checked-children="停用"
            @change="(checked: boolean) => (blockForm.status = checked ? 1 : 0)"
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="unlockOpen" title="账号解锁" width="480px" @ok="handleUnlockSubmit">
      <a-form :label-col="{ span: 5 }" :model="unlockForm">
        <a-form-item label="账号" required>
          <a-input v-model:value="unlockForm.username" placeholder="请输入账号" />
        </a-form-item>
        <a-form-item label="用户ID">
          <a-input-number v-model:value="unlockForm.userId" class="w-full" placeholder="可选" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
