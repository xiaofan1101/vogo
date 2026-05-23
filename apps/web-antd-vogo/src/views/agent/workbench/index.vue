<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type AgentApi,
  approveAgentApi,
  getAgentListApi,
  getAgentShardListApi,
  getAgentTaskListApi,
  rejectAgentApi,
  setAgentDispatchApi,
} from "#/api/agent/agent";

defineOptions({ name: "AgentWorkbench" });

const loading = ref(false);
const actionLoading = ref(false);
const selectedAgentId = ref<string>();
const agents = ref<AgentApi.AgentItem[]>([]);
const tasks = ref<AgentApi.AgentTaskItem[]>([]);
const shards = ref<AgentApi.AgentShardItem[]>([]);

const filters = reactive<AgentApi.AgentListParams>({
  agentId: "",
  capability: "",
  dispatchStatus: undefined,
  onlineStatus: undefined,
  registerStatus: undefined,
});

const totalAgents = computed(() => agents.value.length);
const onlineAgents = computed(() => agents.value.filter((item) => item.online).length);
const schedulableAgents = computed(
  () => agents.value.filter((item) => item.dispatchAllowed && item.online).length,
);
const pendingAgents = computed(
  () => agents.value.filter((item) => item.registerStatus === "pending").length,
);
const runningTasks = computed(() => tasks.value.filter((item) => item.status === "running").length);
const runningShards = computed(
  () =>
    shards.value.filter((item) => item.status === "running" || item.status === "assigned").length,
);

const agentColumns = [
  { dataIndex: "agentId", fixed: "left", title: "Agent ID", width: 220 },
  { dataIndex: "hostname", title: "主机名", width: 160 },
  { dataIndex: "online", title: "在线", width: 90 },
  { dataIndex: "registerStatus", title: "注册状态", width: 110 },
  { dataIndex: "dispatchStatus", title: "调度状态", width: 110 },
  { dataIndex: "capabilities", title: "能力", width: 220 },
  { dataIndex: "availableSlots", title: "Slot", width: 110 },
  { dataIndex: "version", title: "版本", width: 100 },
  { dataIndex: "lastSeenAt", title: "最近心跳", width: 180 },
  { dataIndex: "action", fixed: "right", title: "操作", width: 260 },
];

const taskColumns = [
  { dataIndex: "agentId", title: "Agent", width: 180 },
  { dataIndex: "taskCode", title: "任务编码", width: 180 },
  { dataIndex: "sourceType", title: "模块/类型", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "shardCount", title: "分片数", width: 90 },
  { dataIndex: "readTps", title: "读取 TPS", width: 110 },
  { dataIndex: "cleanTps", title: "计算 TPS", width: 110 },
  { dataIndex: "outputTps", title: "输出 TPS", width: 110 },
  { dataIndex: "lastSeenAt", title: "更新时间", width: 180 },
];

const shardColumns = [
  { dataIndex: "agentId", title: "Agent", width: 180 },
  { dataIndex: "taskId", title: "任务ID", width: 160 },
  { dataIndex: "shardKey", title: "分片 Key", width: 260 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "checkpoint", title: "Checkpoint", width: 260 },
  { dataIndex: "lastSeenAt", title: "更新时间", width: 180 },
];

function registerStatusColor(status?: string) {
  switch (status) {
    case "approved": {
      return "green";
    }
    case "pending": {
      return "orange";
    }
    case "rejected":
    case "revoked": {
      return "red";
    }
    default: {
      return "default";
    }
  }
}

function runtimeStatusColor(status?: string) {
  switch (status) {
    case "assigned": {
      return "blue";
    }
    case "failed": {
      return "red";
    }
    case "running": {
      return "green";
    }
    default: {
      return "default";
    }
  }
}

function taskRowKey(record: AgentApi.AgentTaskItem) {
  return `${record.agentId}-${record.taskId}`;
}

function shardRowKey(record: AgentApi.AgentShardItem) {
  return `${record.agentId}-${record.shardKey}`;
}

async function loadData() {
  loading.value = true;
  try {
    const activeAgentId = selectedAgentId.value;
    const taskParams = activeAgentId ? { agentId: activeAgentId } : undefined;
    const [agentRes, taskRes, shardRes] = await Promise.all([
      getAgentListApi(filters),
      getAgentTaskListApi(taskParams),
      getAgentShardListApi(taskParams),
    ]);
    agents.value = agentRes.items;
    tasks.value = taskRes.items;
    shards.value = shardRes.items;
  } finally {
    loading.value = false;
  }
}

function resetFilters() {
  filters.agentId = "";
  filters.capability = "";
  filters.dispatchStatus = undefined;
  filters.onlineStatus = undefined;
  filters.registerStatus = undefined;
  selectedAgentId.value = undefined;
  loadData();
}

function handleAgentFilter(agentId?: string) {
  selectedAgentId.value = agentId;
  loadData();
}

async function runAgentAction(action: () => Promise<unknown>, successText: string) {
  actionLoading.value = true;
  try {
    await action();
    message.success(successText);
    await loadData();
  } finally {
    actionLoading.value = false;
  }
}

function handleApprove(record: AgentApi.AgentItem) {
  Modal.confirm({
    content: `批准 ${record.agentId} 后，该节点可接收平台调度任务。`,
    title: "批准 Agent 调度",
    onOk: () => runAgentAction(() => approveAgentApi(record.agentId), "已批准 Agent"),
  });
}

function handleDispatch(record: AgentApi.AgentItem, enabled: boolean) {
  const status = enabled ? "enabled" : "disabled";
  Modal.confirm({
    content: enabled
      ? `开启 ${record.agentId} 调度后，符合能力的任务可以下发到该节点。`
      : `禁用 ${record.agentId} 调度后，新的任务不会再下发到该节点。`,
    title: enabled ? "开启调度" : "禁用调度",
    onOk: () =>
      runAgentAction(
        () => setAgentDispatchApi(record.agentId, status),
        enabled ? "已开启调度" : "已禁用调度",
      ),
  });
}

function handleReject(record: AgentApi.AgentItem, status: "rejected" | "revoked") {
  Modal.confirm({
    content:
      status === "rejected"
        ? `拒绝 ${record.agentId} 后，该节点不能被调度。`
        : `吊销 ${record.agentId} 后，该节点证书不再允许接入。`,
    title: status === "rejected" ? "拒绝 Agent" : "吊销 Agent",
    okButtonProps: { danger: true },
    onOk: () =>
      runAgentAction(
        () => rejectAgentApi(record.agentId, status),
        status === "rejected" ? "已拒绝 Agent" : "已吊销 Agent",
      ),
  });
}

async function handleRefresh() {
  await loadData();
  message.success("已刷新 Agent 状态");
}

onMounted(loadData);
</script>

<template>
  <div class="agent-workbench p-4">
    <div class="agent-stats mb-4">
      <a-card>
        <a-statistic title="Agent 总数" :value="totalAgents" />
      </a-card>
      <a-card>
        <a-statistic title="在线 Agent" :value="onlineAgents" />
      </a-card>
      <a-card>
        <a-statistic title="可调度节点" :value="schedulableAgents" />
      </a-card>
      <a-card>
        <a-statistic title="待审批" :value="pendingAgents" />
      </a-card>
      <a-card>
        <a-statistic title="运行任务" :value="runningTasks" />
      </a-card>
      <a-card>
        <a-statistic title="执行分片" :value="runningShards" />
      </a-card>
    </div>

    <a-card class="mb-4" title="节点管理">
      <template #extra>
        <a-button :loading="loading" type="primary" @click="handleRefresh">刷新</a-button>
      </template>

      <div class="agent-filters mb-4">
        <a-input
          v-model:value="filters.agentId"
          allow-clear
          placeholder="Agent ID"
          @press-enter="loadData"
        />
        <a-input
          v-model:value="filters.capability"
          allow-clear
          placeholder="能力，如 kafka / s3 / strategy"
          @press-enter="loadData"
        />
        <a-select v-model:value="filters.registerStatus" allow-clear placeholder="注册状态">
          <a-select-option value="pending">待审批</a-select-option>
          <a-select-option value="approved">已批准</a-select-option>
          <a-select-option value="rejected">已拒绝</a-select-option>
          <a-select-option value="revoked">已吊销</a-select-option>
        </a-select>
        <a-select v-model:value="filters.dispatchStatus" allow-clear placeholder="调度状态">
          <a-select-option value="enabled">已开启</a-select-option>
          <a-select-option value="disabled">已禁用</a-select-option>
        </a-select>
        <a-select v-model:value="filters.onlineStatus" allow-clear placeholder="在线状态">
          <a-select-option value="online">在线</a-select-option>
          <a-select-option value="offline">离线</a-select-option>
        </a-select>
        <div class="agent-filter-actions">
          <a-button type="primary" @click="loadData">搜索</a-button>
          <a-button @click="resetFilters">重置</a-button>
        </div>
      </div>

      <a-table
        :columns="agentColumns"
        :data-source="agents"
        :loading="loading || actionLoading"
        :pagination="{ pageSize: 10 }"
        :scroll="{ x: 1500 }"
        row-key="agentId"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'capabilities'">
            <a-space wrap>
              <a-tag v-for="item in record.capabilities" :key="item" color="blue">
                {{ item }}
              </a-tag>
            </a-space>
          </template>
          <template v-else-if="column.dataIndex === 'online'">
            <a-tag :color="record.online ? 'green' : 'default'">
              {{ record.online ? "在线" : "离线" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'registerStatus'">
            <a-tag :color="registerStatusColor(record.registerStatus)">
              {{ record.registerStatus || "unknown" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'dispatchStatus'">
            <a-tag :color="record.dispatchAllowed ? 'green' : 'orange'">
              {{ record.dispatchAllowed ? "可调度" : "不可调度" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'availableSlots'">
            {{ record.availableSlots }} / {{ record.totalSlots }}
          </template>
          <template v-else-if="column.dataIndex === 'action'">
            <a-space>
              <a-button
                v-if="record.registerStatus !== 'approved'"
                size="small"
                type="primary"
                @click="handleApprove(record)"
              >
                批准
              </a-button>
              <a-button
                v-if="record.registerStatus === 'approved' && !record.dispatchAllowed"
                size="small"
                type="primary"
                @click="handleDispatch(record, true)"
              >
                开启调度
              </a-button>
              <a-button
                v-if="record.dispatchAllowed"
                size="small"
                @click="handleDispatch(record, false)"
              >
                禁用调度
              </a-button>
              <a-button
                v-if="record.registerStatus === 'pending'"
                danger
                size="small"
                @click="handleReject(record, 'rejected')"
              >
                拒绝
              </a-button>
              <a-button danger size="small" @click="handleReject(record, 'revoked')">
                吊销
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-card class="mb-4" title="任务分配">
      <template #extra>
        <a-select
          v-model:value="selectedAgentId"
          allow-clear
          class="agent-selector"
          placeholder="按 Agent 过滤"
          @change="handleAgentFilter"
        >
          <a-select-option v-for="agent in agents" :key="agent.agentId" :value="agent.agentId">
            {{ agent.agentId }}
          </a-select-option>
        </a-select>
      </template>
      <a-table
        :columns="taskColumns"
        :data-source="tasks"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :row-key="taskRowKey"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="runtimeStatusColor(record.status)">
              {{ record.status || "unknown" }}
            </a-tag>
          </template>
          <template
            v-else-if="['readTps', 'cleanTps', 'outputTps'].includes(String(column.dataIndex))"
          >
            {{ Number(record[column.dataIndex] ?? 0).toFixed(2) }}
          </template>
        </template>
      </a-table>
    </a-card>

    <a-card title="分片状态">
      <a-table
        :columns="shardColumns"
        :data-source="shards"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :row-key="shardRowKey"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="runtimeStatusColor(record.status)">
              {{ record.status || "unknown" }}
            </a-tag>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>

<style scoped>
.agent-stats {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 12px;
}

.agent-filters {
  display: grid;
  grid-template-columns: repeat(5, minmax(160px, 1fr)) auto;
  gap: 12px;
}

.agent-filter-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}

.agent-selector {
  width: 260px;
}

@media (max-width: 1280px) {
  .agent-stats {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .agent-filters {
    grid-template-columns: repeat(3, minmax(160px, 1fr));
  }
}
</style>
