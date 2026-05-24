<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { type AgentApi, getAgentShardListApi } from "#/api/agent/agent";

defineOptions({ name: "AgentShard" });

const loading = ref(false);
const shards = ref<AgentApi.AgentShardItem[]>([]);

const filters = reactive({
  agentId: "",
  taskId: "",
});

const columns = [
  { dataIndex: "agentId", title: "Agent", width: 200 },
  { dataIndex: "taskId", title: "任务ID", width: 140 },
  { dataIndex: "shardKey", title: "分片 Key", width: 260 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "checkpoint", title: "Checkpoint", width: 320 },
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

function rowKey(record: AgentApi.AgentShardItem) {
  return `${record.agentId}-${record.taskId}-${record.shardKey}`;
}

async function loadData() {
  loading.value = true;
  try {
    const res = await getAgentShardListApi({
      agentId: filters.agentId || undefined,
      taskId: filters.taskId || undefined,
    });
    shards.value = res.items;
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
  <div class="agent-shard-page p-4">
    <a-card title="执行分片">
      <template #extra>
        <a-button :loading="loading" type="primary" @click="loadData">刷新</a-button>
      </template>

      <div class="agent-shard-filters mb-4">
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
        <div class="agent-shard-actions">
          <a-button type="primary" @click="loadData">搜索</a-button>
          <a-button @click="resetFilters">重置</a-button>
        </div>
      </div>

      <a-table
        :columns="columns"
        :data-source="shards"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :row-key="rowKey"
        :scroll="{ x: 1310 }"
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
.agent-shard-filters {
  display: grid;
  grid-template-columns: repeat(2, minmax(180px, 280px)) 1fr;
  gap: 12px;
}

.agent-shard-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}
</style>
