<script lang="ts" setup>
import { reactive, ref } from "vue";

import { message } from "ant-design-vue";

import { type AgentApi, getAgentFieldListApi } from "#/api/agent/agent";

defineOptions({ name: "AgentField" });

const loading = ref(false);
const fields = ref<AgentApi.AgentFieldItem[]>([]);

const filters = reactive({
  taskId: "",
});

const columns = [
  { dataIndex: "fieldPath", fixed: "left", title: "字段路径", width: 260 },
  { dataIndex: "fieldType", title: "字段类型", width: 120 },
  { dataIndex: "count", title: "采样次数", width: 110 },
  { dataIndex: "nullCount", title: "空值次数", width: 110 },
  { dataIndex: "agentIds", title: "上报 Agent", width: 220 },
  { dataIndex: "sampleValues", title: "样例值", width: 260 },
  { dataIndex: "typeStats", title: "类型统计", width: 240 },
  { dataIndex: "lastSeenAt", title: "最近采集", width: 180 },
];

async function loadData() {
  if (!filters.taskId) {
    fields.value = [];
    message.warning("请输入任务ID后再查询采集字段");
    return;
  }
  loading.value = true;
  try {
    const res = await getAgentFieldListApi({ taskId: filters.taskId });
    fields.value = res.items;
  } finally {
    loading.value = false;
  }
}

function resetFilters() {
  filters.taskId = "";
  fields.value = [];
}
</script>

<template>
  <div class="agent-field-page p-4">
    <a-card title="采集字段">
      <template #extra>
        <a-button :loading="loading" type="primary" @click="loadData">刷新</a-button>
      </template>

      <div class="agent-field-filters mb-4">
        <a-input
          v-model:value="filters.taskId"
          allow-clear
          placeholder="任务ID"
          @press-enter="loadData"
        />
        <div class="agent-field-actions">
          <a-button type="primary" @click="loadData">搜索</a-button>
          <a-button @click="resetFilters">重置</a-button>
        </div>
      </div>

      <a-table
        :columns="columns"
        :data-source="fields"
        :loading="loading"
        :pagination="{ pageSize: 10 }"
        :scroll="{ x: 1490 }"
        row-key="fieldPath"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'agentIds'">
            <a-space wrap>
              <a-tag v-for="agentId in record.agentIds" :key="agentId" color="blue">
                {{ agentId }}
              </a-tag>
            </a-space>
          </template>
          <template v-else-if="column.dataIndex === 'sampleValues'">
            <a-space wrap>
              <a-tag v-for="value in record.sampleValues" :key="value">
                {{ value }}
              </a-tag>
            </a-space>
          </template>
          <template v-else-if="column.dataIndex === 'typeStats'">
            <a-space wrap>
              <a-tag v-for="(count, typeName) in record.typeStats" :key="typeName" color="purple">
                {{ typeName }}: {{ count }}
              </a-tag>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>

<style scoped>
.agent-field-filters {
  display: grid;
  grid-template-columns: minmax(180px, 280px) 1fr;
  gap: 12px;
}

.agent-field-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}
</style>
