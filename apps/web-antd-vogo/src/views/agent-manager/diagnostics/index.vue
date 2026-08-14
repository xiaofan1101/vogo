<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import {
  type AgentManagerApi,
  getAgentDiagnosticsApi,
  getAgentNodesApi,
  getRuntimeEnvironmentOptionsApi,
} from '#/api/agent-manager';
import { $t } from '#/locales';

defineOptions({ name: 'AgentDiagnostics' });

const loading = ref(false);
const errorMessage = ref('');
const items = ref<AgentManagerApi.DiagnosticSample[]>([]);
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const nodes = ref<AgentManagerApi.AgentNode[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  collectedFrom: '',
  collectedTo: '',
  environmentId: undefined as string | undefined,
  nodeId: undefined as string | undefined,
});

const latest = computed(() => items.value[0]);
const environmentOptions = computed(() =>
  environments.value.map((item) => ({
    label: `${item.name} (${item.code})`,
    value: item.id,
  })),
);
const nodeOptions = computed(() =>
  nodes.value
    .filter((item) => !filters.environmentId || item.environmentId === filters.environmentId)
    .map((item) => ({
      label: `${item.name || item.agentId} (${item.agentId})`,
      value: item.id,
    })),
);
const columns = computed(() => [
  { dataIndex: 'node', title: $t('agent-manager.diagnostics.node'), width: 240 },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 190 },
  { dataIndex: 'cpuPercent', title: $t('agent-manager.diagnostics.cpu'), width: 100 },
  { dataIndex: 'memoryBytes', title: $t('agent-manager.diagnostics.memory'), width: 120 },
  { dataIndex: 'heapBytes', title: $t('agent-manager.diagnostics.heap'), width: 120 },
  { dataIndex: 'runningTasks', title: $t('agent-manager.diagnostics.running'), width: 110 },
  { dataIndex: 'queueDepth', title: $t('agent-manager.diagnostics.queue'), width: 100 },
  { dataIndex: 'spoolBytes', title: $t('agent-manager.diagnostics.spool'), width: 120 },
  { dataIndex: 'deadLetterItems', title: $t('agent-manager.diagnostics.deadLetters'), width: 120 },
  { dataIndex: 'websocketRttMs', title: $t('agent-manager.diagnostics.rtt'), width: 110 },
  { dataIndex: 'collectedAt', title: $t('agent-manager.diagnostics.collectedAt'), width: 190 },
]);

function numberValue(value: number | string | undefined) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

function formatBytes(value: number | string | undefined) {
  let bytes = numberValue(value);
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit += 1;
  }
  return `${bytes.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

function toRFC3339(value: string) {
  return value ? new Date(value).toISOString() : undefined;
}

async function loadOptions() {
  const [environmentData, nodeData] = await Promise.all([
    getRuntimeEnvironmentOptionsApi(),
    getAgentNodesApi({ page: 1, pageSize: 100 }),
  ]);
  environments.value = environmentData.items;
  nodes.value = nodeData.items;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const data = await getAgentDiagnosticsApi({
      collectedFrom: toRFC3339(filters.collectedFrom),
      collectedTo: toRFC3339(filters.collectedTo),
      environmentId: filters.environmentId,
      nodeId: filters.nodeId,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    items.value = data.items;
    pagination.total = data.total;
  } catch {
    errorMessage.value = $t('agent-manager.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function search() {
  pagination.current = 1;
  loadData();
}

function reset() {
  filters.collectedFrom = '';
  filters.collectedTo = '';
  filters.environmentId = undefined;
  filters.nodeId = undefined;
  search();
}

function environmentChanged() {
  if (!nodeOptions.value.some((item) => item.value === filters.nodeId)) {
    filters.nodeId = undefined;
  }
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

onMounted(async () => {
  await loadOptions();
  await loadData();
});
</script>

<template>
  <div v-access:code="'agent-manager:diagnostic:list'" class="p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('agent-manager.diagnostics.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">
          {{ $t('agent-manager.diagnostics.description') }}
        </p>
      </div>
      <a-button :loading="loading" @click="loadData">
        {{ $t('agent-manager.common.refresh') }}
      </a-button>
    </div>

    <a-row v-if="latest" class="mb-4" :gutter="[12, 12]">
      <a-col :lg="4" :md="8" :xs="12">
        <a-card size="small">
          <a-statistic
            :precision="1"
            suffix="%"
            :title="$t('agent-manager.diagnostics.cpu')"
            :value="latest.cpuPercent"
          />
        </a-card>
      </a-col>
      <a-col :lg="4" :md="8" :xs="12">
        <a-card size="small">
          <a-statistic
            :title="$t('agent-manager.diagnostics.memory')"
            :value="formatBytes(latest.memoryBytes)"
          />
        </a-card>
      </a-col>
      <a-col :lg="4" :md="8" :xs="12">
        <a-card size="small">
          <a-statistic
            :title="$t('agent-manager.diagnostics.running')"
            :value="latest.runningTasks"
          />
        </a-card>
      </a-col>
      <a-col :lg="4" :md="8" :xs="12">
        <a-card size="small">
          <a-statistic :title="$t('agent-manager.diagnostics.queue')" :value="latest.queueDepth" />
        </a-card>
      </a-col>
      <a-col :lg="4" :md="8" :xs="12">
        <a-card size="small">
          <a-statistic
            :title="$t('agent-manager.diagnostics.deadLetters')"
            :value="latest.deadLetterItems"
          />
        </a-card>
      </a-col>
      <a-col :lg="4" :md="8" :xs="12">
        <a-card size="small">
          <a-statistic
            suffix=" ms"
            :title="$t('agent-manager.diagnostics.rtt')"
            :value="numberValue(latest.websocketRttMs)"
          />
        </a-card>
      </a-col>
    </a-row>

    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('agent-manager.common.environment')">
          <a-select
            v-model:value="filters.environmentId"
            :options="environmentOptions"
            allow-clear
            style="width: 230px"
            @change="environmentChanged"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.diagnostics.node')">
          <a-select
            v-model:value="filters.nodeId"
            :options="nodeOptions"
            allow-clear
            show-search
            style="width: 240px"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.diagnostics.from')">
          <a-input v-model:value="filters.collectedFrom" type="datetime-local" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.diagnostics.to')">
          <a-input v-model:value="filters.collectedTo" type="datetime-local" />
        </a-form-item>
        <a-form-item>
          <a-space>
            <a-button type="primary" @click="search">
              {{ $t('agent-manager.common.search') }}
            </a-button>
            <a-button @click="reset">{{ $t('agent-manager.common.reset') }}</a-button>
          </a-space>
        </a-form-item>
      </a-form>
    </a-card>

    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-card>
      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          showSizeChanger: true,
          total: pagination.total,
        }"
        :scroll="{ x: 1550 }"
        row-key="id"
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'node'">
            <div class="font-medium">{{ record.agentName || record.agentId }}</div>
            <div class="font-mono text-xs text-muted-foreground">{{ record.agentId }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'cpuPercent'">
            {{ record.cpuPercent.toFixed(1) }}%
          </template>
          <template
            v-else-if="['memoryBytes', 'heapBytes', 'spoolBytes'].includes(column.dataIndex)"
          >
            {{ formatBytes(record[column.dataIndex]) }}
          </template>
          <template v-else-if="column.dataIndex === 'websocketRttMs'">
            {{ record.websocketRttMs }} ms
          </template>
        </template>
        <template #emptyText>
          <a-empty :description="$t('agent-manager.diagnostics.empty')" />
        </template>
      </a-table>
    </a-card>
  </div>
</template>
