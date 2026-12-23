<script lang="ts" setup>
import type { Component } from 'vue';

import type { AgentConnectionSummary } from '../connections';

import type { AgentManagerApi } from '#/api/agent-manager';
import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { getAgentNodeResourcesApi } from '#/api/agent-manager';
import HostDisks from '#/components/node-resources/host-disks.vue';
import NodeTrendChart from '#/components/node-resources/trend-chart.vue';
import { usageColor } from '#/components/node-resources/usage';
import TableCellTags from '#/components/table-cell-tags.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { agentTypeLabel } from '#/utils/code-labels';
import { formatFileSize } from '#/utils/format-file-size';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList } from '#/utils/list-text';

import { NODE_STATUS_COLORS } from '../status';
import TaskRunning from './task-running.vue';

/** 「Agent中心 → Agent节点」的节点详情：登记信息、资源情况、运行中任务、证书和连接通道。 */
defineOptions({ name: 'AgentNodeDetailDrawer' });

const props = defineProps<{
  canViewConnections: boolean;
  connection?: AgentConnectionSummary;
  node?: AgentManagerApi.AgentNode;
}>();
const emit = defineEmits<{ refresh: [] }>();
const open = defineModel<boolean>('open', { default: false });

/** 运行中任务由每种 Agent 自己提供：组件和看它要的权限。以后开发新类型时在这里加，没加的不显示。 */
const RUNNING_TASKS: Partial<Record<string, { access: string; component: Component }>> = {
  task: { access: 'job-center:execution:list', component: TaskRunning },
};

const MIB = 1024 * 1024;
const RANGES: MonitorOperationsApi.TimeRange[] = ['1h', '24h', '7d', '30d'];

const router = useRouter();
const { hasAccessByCodes } = useAccess();
const fieldAccess = useFieldAccess('agent-manager:node');
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const loading = ref(false);
const resources = ref<AgentManagerApi.NodeResources>();
const runningRef = ref<{ load: () => Promise<void> }>();
let requestNumber = 0;

const running = computed(() => {
  const provider = props.node && RUNNING_TASKS[props.node.agentType];
  return provider && hasAccessByCodes([provider.access]) ? provider.component : undefined;
});
const memoryPercent = computed(() => {
  const { hostMemoryTotal, hostMemoryUsed } = resources.value ?? {};
  const total = Number(hostMemoryTotal ?? 0);
  return total > 0 && hostMemoryUsed ? (Number(hostMemoryUsed) / total) * 100 : undefined;
});
const channelColumns = computed(() => [
  { dataIndex: 'channel', title: $t('agent-manager.nodes.channel'), width: 130 },
  { dataIndex: 'connected', title: $t('agent-manager.nodes.channelStatus'), width: 150 },
  { dataIndex: 'serverNode', title: $t('agent-manager.nodes.serverNode'), width: 220 },
  {
    dataIndex: 'connectedAt',
    title: $t('agent-manager.nodes.connectedAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    dataIndex: 'lastSeenAt',
    title: $t('agent-manager.nodes.channelLastSeen'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'remoteAddress', title: $t('agent-manager.nodes.remoteAddress'), width: 220 },
]);

function percentText(value: null | number | undefined) {
  return value === null || value === undefined ? '—' : `${value.toFixed(1)}%`;
}

function sizeText(value: null | string | undefined) {
  return value === null || value === undefined ? '—' : formatFileSize(Number(value));
}

function percent(value: number) {
  return `${value.toFixed(1)}%`;
}

/** 和 Server 节点详情同样的六张图；没有权限看的指标不画。 */
const charts = computed(() =>
  [
    { field: 'hostCpuPercent' as const, format: percent, title: 'CPU' },
    {
      field: 'hostMemoryPercent' as const,
      format: percent,
      title: $t('monitor-dashboard.memory'),
    },
    {
      field: 'processCpuPercent' as const,
      format: percent,
      title: $t('monitor-dashboard.processCpu'),
    },
    {
      field: 'processMemory' as const,
      format: (value: number) => formatFileSize(value * MIB),
      title: $t('monitor-dashboard.processMemory'),
    },
    {
      field: 'goroutines' as const,
      format: (value: number) => String(Math.round(value)),
      title: $t('server-center.nodes.detail.goroutines'),
    },
    { field: 'hostDiskPercent' as const, format: percent, title: $t('monitor-dashboard.disk') },
  ].filter((chart) => fieldAccess.canView(`points.${chart.field}`)),
);

function trendPoints(field: Exclude<keyof AgentManagerApi.NodeTrendPoint, 'at'>) {
  // 进程内存按 MB 画，纵轴刻度才是整数。
  const unit = field === 'processMemory' ? MIB : 1;
  return (resources.value?.points ?? []).map((point) => {
    const value = point[field];
    return {
      at: point.at,
      value: value === null || value === undefined ? null : Number(value) / unit,
    };
  });
}

// 切换节点或时间范围时先发出的请求可能后返回，只认最后一次的结果。
async function loadResources() {
  const node = props.node;
  if (!node) return;
  const current = ++requestNumber;
  loading.value = true;
  try {
    const result = await getAgentNodeResourcesApi(node.id, range.value);
    if (current === requestNumber) resources.value = result;
  } finally {
    if (current === requestNumber) loading.value = false;
  }
}

function refresh() {
  emit('refresh');
  return Promise.all([loadResources(), runningRef.value?.load()]);
}

function openDiagnostics() {
  open.value = false;
  return router.push({ path: '/agent-manager/diagnostics', query: { nodeId: props.node?.id } });
}

watch([open, () => props.node?.id], ([visible]) => {
  resources.value = undefined;
  if (visible) loadResources();
});
</script>

<template>
  <a-drawer
    v-model:open="open"
    destroy-on-close
    :title="$t('node-resources.detailTitle', { name: node?.name || node?.agentId || '' })"
    width="min(1060px, 100vw)"
  >
    <template #extra>
      <a-space>
        <a-button
          v-if="hasAccessByCodes(['agent-manager:diagnostic:list'])"
          data-test="agent-node-trends"
          @click="openDiagnostics"
        >
          {{ $t('navigation.AgentDiagnostics') }}
        </a-button>
        <a-button :loading="loading" data-test="agent-node-refresh" @click="refresh">
          {{ $t('common.refresh') }}
        </a-button>
      </a-space>
    </template>

    <div v-if="node" class="space-y-6" data-test="agent-node-detail">
      <a-descriptions bordered :column="{ md: 2, xs: 1 }" size="small">
        <a-descriptions-item :label="$t('agent-manager.nodes.runStatus')">
          <a-tag :color="NODE_STATUS_COLORS[node.status]">
            {{ $t(`agent-manager.status.${node.status}`) }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('agent-manager.common.agentType')">
          {{ agentTypeLabel(node.agentType) }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="fieldAccess.canView('environmentName')"
          :label="$t('agent-manager.common.environment')"
        >
          {{ node.environmentName }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="fieldAccess.canView('hostname')"
          :label="$t('listColumns.hostname')"
        >
          <span class="break-all" dir="ltr">{{ node.hostname || '—' }}</span>
        </a-descriptions-item>
        <a-descriptions-item v-if="fieldAccess.canView('ip')" :label="$t('listFilter.ip')">
          <span dir="ltr">{{ node.ip || '—' }}</span>
        </a-descriptions-item>
        <a-descriptions-item
          v-if="fieldAccess.canView('version')"
          :label="$t('listColumns.version')"
        >
          <span dir="ltr">{{ node.version || '—' }}</span>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.operatingSystem')">
          <span dir="ltr">{{ [node.os, node.arch].filter(Boolean).join(' / ') || '—' }}</span>
        </a-descriptions-item>
        <a-descriptions-item
          v-if="fieldAccess.canView('lastSeenAt')"
          :label="$t('agent-manager.nodes.lastSeen')"
        >
          {{ formatDateTime(node.lastSeenAt) || '—' }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="fieldAccess.canView('labels')"
          :label="$t('agent-manager.nodes.labels')"
          :span="2"
        >
          <TableCellTags :items="node.labels" empty-text="—" />
        </a-descriptions-item>
      </a-descriptions>

      <a-spin :spinning="loading">
        <section data-test="agent-node-resources">
          <div class="mb-3 flex flex-wrap items-baseline justify-between gap-2">
            <h3 class="m-0 text-base font-medium">{{ $t('node-resources.host') }}</h3>
            <span v-if="resources?.collectedAt" class="text-sm text-muted-foreground">
              <a-tag v-if="resources.stale" color="orange" data-test="agent-node-stale">
                {{ $t('node-resources.stale') }}
              </a-tag>
              {{ $t('node-resources.sampledAt') }} {{ formatDateTime(resources.collectedAt) }}
            </span>
          </div>
          <template v-if="resources?.collectedAt">
            <a-descriptions bordered :column="{ md: 2, xs: 1 }" size="small">
              <a-descriptions-item
                v-if="fieldAccess.canView('hostCpuPercent')"
                :label="$t('node-resources.cpu')"
              >
                <span dir="ltr" :style="{ color: usageColor(resources.hostCpuPercent) }">
                  {{ percentText(resources.hostCpuPercent) }}
                </span>
              </a-descriptions-item>
              <a-descriptions-item
                v-if="
                  fieldAccess.canView('hostMemoryUsed') && fieldAccess.canView('hostMemoryTotal')
                "
                :label="$t('node-resources.memory')"
              >
                <span dir="ltr" :style="{ color: usageColor(memoryPercent) }">
                  {{ sizeText(resources.hostMemoryUsed) }} /
                  {{ sizeText(resources.hostMemoryTotal) }} ({{ percentText(memoryPercent) }})
                </span>
              </a-descriptions-item>
              <a-descriptions-item
                v-if="fieldAccess.canView('processCpuPercent')"
                :label="$t('monitor-dashboard.processCpu')"
              >
                <span dir="ltr">{{ percentText(resources.processCpuPercent) }}</span>
              </a-descriptions-item>
              <a-descriptions-item
                v-if="fieldAccess.canView('processMemory')"
                :label="$t('monitor-dashboard.processMemory')"
              >
                <span dir="ltr">{{ sizeText(resources.processMemory) }}</span>
              </a-descriptions-item>
            </a-descriptions>
            <p class="mb-0 mt-2 text-sm text-muted-foreground">
              {{ $t('node-resources.hostHint') }}
            </p>
            <div class="mb-3 mt-4 flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm text-muted-foreground">
                {{ $t('node-resources.trendHint') }}
              </span>
              <a-select
                v-model:value="range"
                :aria-label="$t('monitor-dashboard.rangeLabel')"
                class="w-40"
                data-test="agent-node-range"
                :options="
                  RANGES.map((value) => ({ label: $t(`monitor-dashboard.range${value}`), value }))
                "
                @change="loadResources"
              />
            </div>
            <div class="grid grid-cols-1 gap-4 md:grid-cols-2" data-test="agent-node-charts">
              <NodeTrendChart
                v-for="chart in charts"
                :key="chart.field"
                :format="chart.format"
                :points="trendPoints(chart.field)"
                :range="resources.range"
                :title="chart.title"
              />
            </div>
          </template>
          <a-empty
            v-else-if="resources"
            data-test="agent-node-no-report"
            :description="$t('node-resources.noReport')"
          />
          <div v-else class="h-24"></div>
        </section>
      </a-spin>

      <HostDisks
        v-if="resources?.collectedAt"
        :disks="resources.disks ?? []"
        :sampled-at="resources.disksAt"
      />

      <component :is="running" v-if="running" ref="runningRef" :node-id="node.id" />

      <section>
        <h3 class="mb-3 mt-0 text-base font-medium">
          {{ $t('agent-manager.nodes.connection') }}
        </h3>
        <a-descriptions bordered :column="{ md: 2, xs: 1 }" size="small">
          <a-descriptions-item
            v-if="fieldAccess.canView('certificateFingerprint')"
            :label="$t('agent-manager.nodes.certificateFingerprint')"
          >
            <span class="break-all font-mono text-xs" dir="ltr">
              {{ node.certificateFingerprint || '—' }}
            </span>
          </a-descriptions-item>
          <a-descriptions-item
            v-if="fieldAccess.canView('credentialExpiresAt')"
            :label="$t('agent-manager.nodes.credentialExpiresAt')"
          >
            {{ formatDateTime(node.credentialExpiresAt) || '—' }}
          </a-descriptions-item>
          <a-descriptions-item
            v-if="fieldAccess.canView('registeredAt')"
            :label="$t('agent-manager.nodes.registeredAt')"
          >
            {{ formatDateTime(node.registeredAt) || '—' }}
          </a-descriptions-item>
          <a-descriptions-item
            v-if="fieldAccess.canView('capabilities')"
            :label="$t('agent-manager.nodes.capabilities')"
          >
            <TableCellTags :items="node.capabilities" empty-text="—" />
          </a-descriptions-item>
          <template v-if="canViewConnections && connection">
            <a-descriptions-item :label="$t('agent-manager.nodes.protocolVersion')">
              {{ connection.protocolVersion || '—' }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('agent-manager.nodes.serverNode')">
              {{ joinList(connection.serverNodes) || '—' }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('agent-manager.nodes.connectionFingerprint')" :span="2">
              <span class="break-all font-mono text-xs" dir="ltr">
                {{ connection.certificateFingerprint || '—' }}
              </span>
            </a-descriptions-item>
          </template>
        </a-descriptions>
        <template v-if="canViewConnections">
          <h4 class="mb-3 mt-4 font-medium">{{ $t('agent-manager.nodes.channelDetails') }}</h4>
          <a-table
            :columns="channelColumns"
            :data-source="connection?.channels ?? []"
            :pagination="false"
            row-key="key"
            :scroll="{ x: 'max-content' }"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <span v-if="column.dataIndex === 'channel'" class="font-mono">
                {{ record.channel }}
              </span>
              <a-tag
                v-else-if="column.dataIndex === 'connected'"
                :color="record.connected ? 'green' : 'default'"
              >
                {{
                  record.connected
                    ? $t('agent-manager.nodes.connected')
                    : $t('agent-manager.nodes.disconnected')
                }}
              </a-tag>
              <template v-else-if="['connectedAt', 'lastSeenAt'].includes(column.dataIndex)">
                {{ formatDateTime(record[column.dataIndex]) || '—' }}
              </template>
              <template v-else>{{ record[column.dataIndex] || '—' }}</template>
            </template>
            <template #emptyText>
              <a-empty :description="$t('agent-manager.nodes.noChannelData')" />
            </template>
          </a-table>
        </template>
      </section>
    </div>
  </a-drawer>
</template>
