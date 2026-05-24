<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type AgentApi,
  approveAgentApi,
  getAgentListApi,
  rejectAgentApi,
  setAgentDispatchApi,
} from "#/api/agent/agent";

defineOptions({ name: "AgentNode" });

const loading = ref(false);
const actionLoading = ref(false);
const agents = ref<AgentApi.AgentItem[]>([]);
const detailOpen = ref(false);
const selectedAgent = ref<AgentApi.AgentItem>();

const filters = reactive<AgentApi.AgentListParams>({
  agentId: "",
  capability: "",
  dispatchStatus: undefined,
  onlineStatus: undefined,
  registerStatus: undefined,
});

const columns = [
  { dataIndex: "agentId", fixed: "left", title: "Agent ID", width: 220 },
  { dataIndex: "hostname", title: "主机名", width: 160 },
  { dataIndex: "agentIp", title: "Agent IP", width: 180 },
  { dataIndex: "online", title: "在线", width: 90 },
  { dataIndex: "registerStatus", title: "注册状态", width: 110 },
  { dataIndex: "dispatchStatus", title: "调度状态", width: 110 },
  { dataIndex: "capabilities", title: "能力", width: 220 },
  { dataIndex: "availableSlots", title: "Slot", width: 110 },
  { dataIndex: "version", title: "版本", width: 100 },
  { dataIndex: "lastSeenAt", title: "最近心跳", width: 180 },
  { dataIndex: "action", fixed: "right", title: "操作", width: 320 },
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

function showAgentDetail(record: AgentApi.AgentItem) {
  selectedAgent.value = record;
  detailOpen.value = true;
}

function emptyText(value?: string) {
  return value || "-";
}

function formatAgentIp(items?: string[]) {
  return items && items.length > 0 ? items.join(", ") : "-";
}

async function loadData() {
  loading.value = true;
  try {
    const res = await getAgentListApi(filters);
    agents.value = res.items;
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
        : `吊销 ${record.agentId} 后，该节点不能再接收调度任务。`,
    okButtonProps: { danger: true },
    title: status === "rejected" ? "拒绝 Agent" : "吊销 Agent",
    onOk: () =>
      runAgentAction(
        () => rejectAgentApi(record.agentId, status),
        status === "rejected" ? "已拒绝 Agent" : "已吊销 Agent",
      ),
  });
}

onMounted(loadData);
</script>

<template>
  <div class="agent-node-page p-4">
    <a-card title="节点管理">
      <template #extra>
        <a-button :loading="loading" type="primary" @click="loadData">刷新</a-button>
      </template>

      <div class="agent-node-filters mb-4">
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
        <div class="agent-node-actions">
          <a-button type="primary" @click="loadData">搜索</a-button>
          <a-button @click="resetFilters">重置</a-button>
        </div>
      </div>

      <a-table
        :columns="columns"
        :data-source="agents"
        :loading="loading || actionLoading"
        :pagination="{ pageSize: 10 }"
        :scroll="{ x: 1680 }"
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
          <template v-else-if="column.dataIndex === 'agentIp'">
            <a-tooltip :title="formatAgentIp(record.agentIp)">
              <span class="agent-ip-text">{{ formatAgentIp(record.agentIp) }}</span>
            </a-tooltip>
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
              <a-button size="small" @click="showAgentDetail(record)">详情</a-button>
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

    <a-modal v-model:open="detailOpen" title="节点详情" :footer="null" width="760px">
      <a-descriptions v-if="selectedAgent" bordered :column="2" size="small">
        <a-descriptions-item label="Agent ID" :span="2">
          {{ selectedAgent.agentId }}
        </a-descriptions-item>
        <a-descriptions-item label="主机名">
          {{ emptyText(selectedAgent.hostname) }}
        </a-descriptions-item>
        <a-descriptions-item label="版本">
          {{ emptyText(selectedAgent.version) }}
        </a-descriptions-item>
        <a-descriptions-item label="Agent IP" :span="2">
          {{ formatAgentIp(selectedAgent.agentIp) }}
        </a-descriptions-item>
        <a-descriptions-item label="在线状态">
          <a-tag :color="selectedAgent.online ? 'green' : 'default'">
            {{ selectedAgent.online ? "在线" : "离线" }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="注册状态">
          <a-tag :color="registerStatusColor(selectedAgent.registerStatus)">
            {{ selectedAgent.registerStatus || "unknown" }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="调度状态">
          <a-tag :color="selectedAgent.dispatchAllowed ? 'green' : 'orange'">
            {{ selectedAgent.dispatchAllowed ? "可调度" : "不可调度" }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="Slot">
          {{ selectedAgent.availableSlots }} / {{ selectedAgent.totalSlots }}
        </a-descriptions-item>
        <a-descriptions-item label="最近心跳">
          {{ emptyText(selectedAgent.lastSeenAt) }}
        </a-descriptions-item>
        <a-descriptions-item label="注册时间">
          {{ emptyText(selectedAgent.registeredAt) }}
        </a-descriptions-item>
        <a-descriptions-item label="批准时间">
          {{ emptyText(selectedAgent.approvedAt) }}
        </a-descriptions-item>
        <a-descriptions-item label="节点能力" :span="2">
          <a-space v-if="selectedAgent.capabilities.length > 0" wrap>
            <a-tag v-for="item in selectedAgent.capabilities" :key="item" color="blue">
              {{ item }}
            </a-tag>
          </a-space>
          <span v-else>-</span>
        </a-descriptions-item>
        <a-descriptions-item label="备注" :span="2">
          {{ emptyText(selectedAgent.remark) }}
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>
  </div>
</template>

<style scoped>
.agent-node-filters {
  display: grid;
  grid-template-columns: repeat(5, minmax(150px, 1fr)) auto;
  gap: 12px;
}

.agent-node-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}

@media (max-width: 1280px) {
  .agent-node-filters {
    grid-template-columns: repeat(3, minmax(150px, 1fr));
  }
}

.agent-ip-text {
  display: inline-block;
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: middle;
  white-space: nowrap;
}
</style>
