<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { type AgentApi, getAgentTaskListApi } from "#/api/agent/agent";

defineOptions({ name: "AgentTask" });

const loading = ref(false);
const tasks = ref<AgentApi.AgentTaskItem[]>([]);

const filters = reactive({
  agentId: "",
  taskId: "",
});

const columns = [
  { dataIndex: "agentId", title: "Agent", width: 200 },
  { dataIndex: "taskId", title: "任务ID", width: 140 },
  { dataIndex: "taskCode", title: "任务编码", width: 180 },
  { dataIndex: "sourceType", title: "模块/类型", width: 110 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "shardCount", title: "分片数", width: 90 },
  { dataIndex: "readTps", title: "读取 TPS", width: 110 },
  { dataIndex: "cleanTps", title: "计算 TPS", width: 110 },
  { dataIndex: "outputTps", title: "输出 TPS", width: 110 },
  { dataIndex: "configVersion", title: "配置版本", width: 110 },
  { dataIndex: "lastSeenAt", title: "更新时间", width: 180 },
];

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

function rowKey(record: AgentApi.AgentTaskItem) {
  return `${record.agentId}-${record.taskId}`;
}

async function loadData() {
  loading.value = true;
  try {
    const res = await getAgentTaskListApi({
      agentId: filters.agentId || undefined,
      taskId: filters.taskId || undefined,
    });
    tasks.value = res.items;
  } finally {
    loading.value = false;
  }
}

function resetFilters() {
  filters.agentId = "";
  filters.taskId = "";
  loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="agent-task-page p-4">
    <a-card title="运行任务">
      <template #extra>
        <a-button :loading="loading" type="primary" @click="loadData">刷新</a-button>
      </template>

      <div class="agent-task-filters mb-4">
        <a-input
          v-model:value="filters.agentId"
          allow-clear
          placeholder="Agent ID"
          @press-enter="loadData"
        />
        <a-input
          v-model:value="filters.taskId"
          allow-clear
          placeholder="任务ID"
          @press-enter="loadData"
        />
        <div class="agent-task-actions">
          <a-button type="primary" @click="loadData">搜索</a-button>
          <a-button @click="resetFilters">重置</a-button>
        </div>
      </div>

      <a-table
        :columns="columns"
        :data-source="tasks"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :row-key="rowKey"
        :scroll="{ x: 1340 }"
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
  </div>
</template>

<style scoped>
.agent-task-filters {
  display: grid;
  grid-template-columns: repeat(2, minmax(180px, 280px)) 1fr;
  gap: 12px;
}

.agent-task-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}
</style>
