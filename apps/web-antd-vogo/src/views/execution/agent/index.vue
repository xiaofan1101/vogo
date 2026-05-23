<script lang="ts" setup>
import { computed, onMounted, ref } from "vue";

import { message } from "ant-design-vue";

import {
  type ExecutionApi,
  getExecutionAgentListApi,
  getExecutionAgentShardListApi,
  getExecutionAgentTaskListApi,
} from "#/api/execution/agent";

defineOptions({ name: "ExecutionAgent" });

const loading = ref(false);
const selectedAgentId = ref<string>();
const agents = ref<ExecutionApi.AgentItem[]>([]);
const tasks = ref<ExecutionApi.AgentTaskItem[]>([]);
const shards = ref<ExecutionApi.AgentShardItem[]>([]);

const onlineAgents = computed(() => agents.value.filter((item) => item.online).length);
const runningTasks = computed(() => tasks.value.filter((item) => item.status === "running").length);
const runningShards = computed(
  () =>
    shards.value.filter((item) => item.status === "running" || item.status === "assigned").length,
);

const agentColumns = [
  { dataIndex: "agentId", title: "Agent ID" },
  { dataIndex: "hostname", title: "主机名" },
  { dataIndex: "online", title: "在线状态", width: 110 },
  { dataIndex: "dispatchAllowed", title: "派发状态", width: 110 },
  { dataIndex: "capabilities", title: "能力" },
  { dataIndex: "availableSlots", title: "可用 Slot", width: 120 },
  { dataIndex: "version", title: "版本", width: 110 },
  { dataIndex: "lastSeenAt", title: "最近心跳", width: 180 },
];

const taskColumns = [
  { dataIndex: "agentId", title: "Agent" },
  { dataIndex: "taskCode", title: "任务编码" },
  { dataIndex: "sourceType", title: "输入类型", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "shardCount", title: "分片数", width: 90 },
  { dataIndex: "configVersion", title: "配置版本", width: 100 },
  { dataIndex: "readTps", title: "读取 TPS", width: 110 },
  { dataIndex: "cleanTps", title: "清洗 TPS", width: 110 },
  { dataIndex: "outputTps", title: "输出 TPS", width: 110 },
  { dataIndex: "lastSeenAt", title: "更新时间", width: 180 },
];

const shardColumns = [
  { dataIndex: "agentId", title: "Agent" },
  { dataIndex: "taskId", title: "任务ID", width: 150 },
  { dataIndex: "shardKey", title: "分片 Key" },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "checkpoint", title: "Checkpoint" },
  { dataIndex: "configVersion", title: "配置版本", width: 100 },
  { dataIndex: "lastSeenAt", title: "更新时间", width: 180 },
];

function agentStatusColor(status?: string) {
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

function taskRowKey(record: ExecutionApi.AgentTaskItem) {
  return `${record.agentId}-${record.taskId}`;
}

function shardRowKey(record: ExecutionApi.AgentShardItem) {
  return `${record.agentId}-${record.shardKey}`;
}

async function loadData() {
  loading.value = true;
  try {
    const params = selectedAgentId.value ? { agentId: selectedAgentId.value } : undefined;
    const [agentRes, taskRes, shardRes] = await Promise.all([
      getExecutionAgentListApi(),
      getExecutionAgentTaskListApi(params),
      getExecutionAgentShardListApi(params),
    ]);
    agents.value = agentRes.items;
    tasks.value = taskRes.items;
    shards.value = shardRes.items;
  } finally {
    loading.value = false;
  }
}

function handleAgentFilter(agentId?: string) {
  selectedAgentId.value = agentId;
  loadData();
}

async function handleRefresh() {
  await loadData();
  message.success("已刷新执行节点状态");
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="rule-agent-stats mb-4">
      <a-card>
        <a-statistic title="在线 Agent" :value="onlineAgents" />
      </a-card>
      <a-card>
        <a-statistic title="运行任务" :value="runningTasks" />
      </a-card>
      <a-card>
        <a-statistic title="执行分片" :value="runningShards" />
      </a-card>
    </div>

    <a-card class="mb-4" title="执行节点">
      <template #extra>
        <a-space>
          <a-select
            v-model:value="selectedAgentId"
            allow-clear
            class="rule-agent-filter"
            placeholder="筛选 Agent"
            @change="handleAgentFilter"
          >
            <a-select-option v-for="agent in agents" :key="agent.agentId" :value="agent.agentId">
              {{ agent.agentId }}
            </a-select-option>
          </a-select>
          <a-button :loading="loading" type="primary" @click="handleRefresh">刷新</a-button>
        </a-space>
      </template>
      <a-table
        :columns="agentColumns"
        :data-source="agents"
        :loading="loading"
        :pagination="false"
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
          <template v-else-if="column.dataIndex === 'dispatchAllowed'">
            <a-tag :color="record.dispatchAllowed ? 'green' : 'orange'">
              {{ record.dispatchAllowed ? "已授权" : "未授权" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'availableSlots'">
            {{ record.availableSlots }} / {{ record.totalSlots }}
          </template>
        </template>
      </a-table>
    </a-card>

    <a-card class="mb-4" title="运行任务">
      <a-table
        :columns="taskColumns"
        :data-source="tasks"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :row-key="taskRowKey"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="agentStatusColor(record.status)">{{ record.status || "unknown" }}</a-tag>
          </template>
          <template
            v-else-if="['readTps', 'cleanTps', 'outputTps'].includes(String(column.dataIndex))"
          >
            {{ Number(record[column.dataIndex] ?? 0).toFixed(2) }}
          </template>
        </template>
      </a-table>
    </a-card>

    <a-card title="执行分片">
      <a-table
        :columns="shardColumns"
        :data-source="shards"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :row-key="shardRowKey"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="agentStatusColor(record.status)">{{ record.status || "unknown" }}</a-tag>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>

<style scoped>
.rule-agent-stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.rule-agent-filter {
  width: 220px;
}
</style>
