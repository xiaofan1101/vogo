<script lang="ts" setup>
import type { MonitorOperationsApi } from '#/api/monitor/operations';
import type { ServerCenterApi } from '#/api/server-center';

import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { getServerNodeMetricsApi } from '#/api/server-center';
import HostDisks from '#/components/node-resources/host-disks.vue';
import NodeTrendChart from '#/components/node-resources/trend-chart.vue';
import { usageColor } from '#/components/node-resources/usage';
import { $t } from '#/locales';
import { formatFileSize } from '#/utils/format-file-size';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { formatUptime } from '#/views/monitor/format-uptime';

import { masterKeyRoleText, PROBE_COLORS, probeText } from '../../encryption/options';
import { formatTime, gatewayStatus, nodeKeyStateText, nodeKeyStatus, t } from '../options';
import RunningTasks from './running-tasks.vue';

/** 「Server中心 → Server节点」的节点详情：登记信息、Agent 网关、主密钥，以及这台节点自己采的资源样本。 */
defineOptions({ name: 'ServerNodeDetailDrawer' });

const props = defineProps<{
  list?: ServerCenterApi.NodeList;
  node?: ServerCenterApi.ServerNode;
}>();
const emit = defineEmits<{ refresh: [] }>();
const open = defineModel<boolean>('open', { default: false });

const PROFILING_CODE = 'server-center:profiling:list';
const RUNNING_TASKS_CODE = 'system:cron:log-list';
const MIB = 1024 * 1024;
const RANGES: MonitorOperationsApi.TimeRange[] = ['1h', '24h', '7d', '30d'];

const router = useRouter();
const { hasAccessByCodes } = useAccess();
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const loading = ref(false);
const metrics = ref<ServerCenterApi.NodeMetrics>();
const runningRef = ref<{ load: () => Promise<void> }>();
let requestNumber = 0;

const gateway = computed(() => props.node && gatewayStatus(props.node));
const uptime = computed(() => {
  const node = props.node;
  if (!node) return '—';
  const seconds = (Date.parse(node.lastRenewAt) - Date.parse(node.startedAt)) / 1000;
  return seconds >= 0 ? formatUptime(seconds) : '—';
});

const keyStatus = computed(() =>
  props.node && props.list ? nodeKeyStatus(props.node, props.list) : undefined,
);
// 离线和还没上报的节点不知道现在持有哪些，不逐把列出；没登记的主密钥只列这台有的。
const keyRows = computed(() => {
  const node = props.node;
  if (!node?.online || !node.masterKeysReportedAt) return [];
  return (props.list?.masterKeys ?? [])
    .map((key) => ({ ...key, held: node.masterKeys.includes(key.fingerprint) }))
    .filter((key) => key.held || key.role !== 'unregistered');
});
const keyColumns = computed(() => [
  {
    dataIndex: 'fingerprint',
    key: 'fingerprint',
    title: $t('server-center.encryption.localKeys.fingerprint'),
    width: 220,
  },
  { key: 'role', title: $t('server-center.encryption.localKeys.role'), width: 120 },
  {
    key: 'generatedAt',
    title: $t('server-center.encryption.localKeys.generatedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { key: 'status', title: t('status'), width: LIST_WIDTH.status },
]);

function percent(value: number) {
  return `${value.toFixed(1)}%`;
}

function usage(used: number, total: number, ratio: number) {
  return `${formatFileSize(used)} / ${formatFileSize(total)} (${percent(ratio)})`;
}

const charts = computed(() => [
  { format: percent, key: 'cpuPercent' as const, title: 'CPU' },
  { format: percent, key: 'memoryPercent' as const, title: $t('monitor-dashboard.memory') },
  { format: percent, key: 'processCpuPercent' as const, title: $t('monitor-dashboard.processCpu') },
  {
    format: (value: number) => formatFileSize(value * MIB),
    key: 'processMemory' as const,
    title: $t('monitor-dashboard.processMemory'),
  },
  {
    format: (value: number) => String(Math.round(value)),
    key: 'goroutines' as const,
    title: t('detail.goroutines'),
  },
  { format: percent, key: 'diskPercent' as const, title: $t('monitor-dashboard.disk') },
]);

function trendPoints(key: Exclude<keyof ServerCenterApi.NodeTrendPoint, 'at'>) {
  // 进程内存按 MB 画，纵轴刻度才是整数。
  const unit = key === 'processMemory' ? MIB : 1;
  return (metrics.value?.items ?? []).map((item) => {
    const value = item[key];
    return { at: item.at, value: value === null ? null : value / unit };
  });
}

// 切换节点或时间范围时，先发出的请求可能后返回，只认最后一次的结果。
async function loadMetrics() {
  const node = props.node;
  if (!node) return;
  const current = ++requestNumber;
  loading.value = true;
  try {
    const result = await getServerNodeMetricsApi({
      instanceId: node.instanceId,
      nodeId: node.nodeId,
      range: range.value,
    });
    if (current === requestNumber) metrics.value = result;
  } finally {
    if (current === requestNumber) loading.value = false;
  }
}

function refresh() {
  emit('refresh');
  return Promise.all([loadMetrics(), runningRef.value?.load()]);
}

function openProfiling() {
  open.value = false;
  return router.push({ name: 'ServerProfiling' });
}

watch([open, () => props.node?.nodeId, () => props.node?.instanceId], ([visible]) => {
  metrics.value = undefined;
  if (visible) loadMetrics();
});
</script>

<template>
  <a-drawer
    v-model:open="open"
    :title="t('detail.title', { node: `${node?.name} #${node?.nodeId}` })"
    destroy-on-close
    width="min(1060px, 100vw)"
  >
    <template #extra>
      <a-space>
        <a-button
          v-if="hasAccessByCodes([PROFILING_CODE])"
          data-test="server-node-detail-profiling"
          @click="openProfiling"
        >
          {{ $t('navigation.ServerProfiling') }}
        </a-button>
        <a-button :loading="loading" data-test="server-node-detail-refresh" @click="refresh">
          {{ t('refresh') }}
        </a-button>
      </a-space>
    </template>

    <div v-if="node" class="space-y-6" data-test="server-node-detail">
      <a-descriptions bordered :column="{ md: 2, xs: 1 }" size="small">
        <a-descriptions-item :label="t('status')">
          <a-tag :color="node.online ? 'green' : 'default'">
            {{ node.online ? t('online') : t('offline') }}
          </a-tag>
          <a-tag v-if="node.current" color="blue">{{ t('currentNode') }}</a-tag>
        </a-descriptions-item>
        <a-descriptions-item :label="t('ip')">
          <span dir="ltr">{{ node.ip || '—' }}</span>
        </a-descriptions-item>
        <a-descriptions-item :label="t('detail.hostname')">
          <span class="break-all" dir="ltr">{{ node.hostname || '—' }}</span>
        </a-descriptions-item>
        <a-descriptions-item :label="t('detail.instanceId')">
          <span class="break-all" dir="ltr">{{ node.instanceId }}</span>
        </a-descriptions-item>
        <a-descriptions-item
          v-if="node.podName && node.podName !== node.hostname"
          :label="t('detail.podName')"
        >
          <span class="break-all" dir="ltr">{{ node.podName }}</span>
        </a-descriptions-item>
        <a-descriptions-item :label="t('version')">{{ node.version || '—' }}</a-descriptions-item>
        <a-descriptions-item :label="$t('listColumns.commit')">
          <span class="break-all" dir="ltr">
            {{ node.commit && node.commit !== 'dev' ? node.commit : '—' }}
          </span>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('listColumns.builtAt')">
          {{ formatTime(node.builtAt) }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('startedAt')">
          {{ formatTime(node.startedAt) }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('lastRenewAt')">
          {{ formatTime(node.lastRenewAt) }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('detail.uptime')">{{ uptime }}</a-descriptions-item>
        <a-descriptions-item :label="t('gateway')">
          <div data-test="server-node-detail-gateway">
            <a-tag v-if="gateway?.color" :color="gateway.color">{{ gateway.text }}</a-tag>
            <span v-else>{{ gateway?.text }}</span>
            <div v-if="gateway?.hint" class="mt-1 text-sm text-muted-foreground">
              {{ gateway.hint }}
            </div>
          </div>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('server-center.encryption.probe.title')">
          <div v-if="node.probe" data-test="server-node-detail-probe">
            <a-tag :color="PROBE_COLORS[node.probe.probeStatus]">{{ probeText(node.probe) }}</a-tag>
            <div v-if="node.probe.probedAt" class="mt-1 text-sm text-muted-foreground">
              {{ formatTime(node.probe.probedAt) }}
            </div>
          </div>
          <span v-else>—</span>
        </a-descriptions-item>
      </a-descriptions>

      <section>
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 class="m-0 text-base font-medium">{{ t('detail.resources') }}</h3>
          <a-select
            v-model:value="range"
            :aria-label="$t('monitor-dashboard.rangeLabel')"
            class="w-40"
            data-test="server-node-detail-range"
            :options="
              RANGES.map((value) => ({ label: $t(`monitor-dashboard.range${value}`), value }))
            "
            @change="loadMetrics"
          />
        </div>
        <a-spin :spinning="loading">
          <template v-if="metrics?.latest">
            <a-alert
              v-if="metrics.latest.message"
              class="mb-3"
              :message="metrics.latest.message"
              show-icon
              type="warning"
            />
            <a-descriptions
              bordered
              :column="{ md: 2, xs: 1 }"
              data-test="server-node-detail-latest"
              size="small"
            >
              <a-descriptions-item label="CPU">
                <span dir="ltr" :style="{ color: usageColor(metrics.latest.cpuPercent) }">
                  {{ percent(metrics.latest.cpuPercent) }}
                </span>
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor-dashboard.memory')">
                <span dir="ltr" :style="{ color: usageColor(metrics.latest.memoryPercent) }">{{
                  usage(
                    metrics.latest.memoryUsed,
                    metrics.latest.memoryTotal,
                    metrics.latest.memoryPercent,
                  )
                }}</span>
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor-dashboard.processCpu')">
                {{ percent(metrics.latest.processCpuPercent) }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor-dashboard.processMemory')">
                <span dir="ltr">{{ formatFileSize(metrics.latest.processMemory) }}</span>
              </a-descriptions-item>
              <a-descriptions-item :label="t('detail.goroutines')">
                {{ metrics.latest.goroutines }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor-dashboard.disk')">
                <span dir="ltr">{{
                  usage(
                    metrics.latest.diskUsed,
                    metrics.latest.diskTotal,
                    metrics.latest.diskPercent,
                  )
                }}</span>
              </a-descriptions-item>
              <a-descriptions-item
                v-for="item in [
                  {
                    available: metrics.latest.databaseAvailable,
                    label: $t('operations.monitor.database'),
                  },
                  { available: metrics.latest.redisAvailable, label: 'Redis' },
                ]"
                :key="item.label"
                :label="item.label"
              >
                <a-tag :color="item.available ? 'green' : 'red'">
                  {{
                    item.available
                      ? $t('operations.common.available')
                      : $t('operations.common.unavailable')
                  }}
                </a-tag>
              </a-descriptions-item>
              <a-descriptions-item :label="t('detail.sampledAt')">
                {{ formatTime(metrics.latest.at) }}
                <a-tag
                  v-if="metrics.stale"
                  class="ms-2"
                  color="orange"
                  data-test="server-node-detail-stale"
                >
                  {{ $t('node-resources.stale') }}
                </a-tag>
              </a-descriptions-item>
            </a-descriptions>
            <p class="my-3 text-sm text-muted-foreground">{{ t('detail.trendHint') }}</p>
            <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
              <NodeTrendChart
                v-for="chart in charts"
                :key="chart.key"
                :format="chart.format"
                :points="trendPoints(chart.key)"
                :range="metrics.range"
                :title="chart.title"
              />
            </div>
          </template>
          <a-empty
            v-else-if="metrics"
            data-test="server-node-detail-no-samples"
            :description="t('detail.noSamples')"
          />
          <div v-else class="h-24"></div>
        </a-spin>
      </section>

      <HostDisks v-if="metrics" :disks="metrics.disks" :sampled-at="metrics.disksAt" />

      <RunningTasks
        v-if="hasAccessByCodes([RUNNING_TASKS_CODE])"
        ref="runningRef"
        :instance-id="node.instanceId"
        :node-id="node.nodeId"
      />

      <section>
        <h3 class="mb-3 mt-0 text-base font-medium">{{ t('masterKeys') }}</h3>
        <a-table
          v-if="keyRows.length > 0"
          data-test="server-node-detail-keys"
          :columns="keyColumns"
          :data-source="keyRows"
          :pagination="false"
          row-key="fingerprint"
          :scroll="{ x: 'max-content' }"
          size="small"
        >
          <template #bodyCell="{ column, record }">
            <span v-if="column.key === 'fingerprint'" class="font-mono" dir="ltr">{{
              record.fingerprint
            }}</span>
            <template v-else-if="column.key === 'role'">{{
              masterKeyRoleText(record.role)
            }}</template>
            <template v-else-if="column.key === 'generatedAt'">{{
              formatTime(record.generatedAt)
            }}</template>
            <a-tag v-else-if="column.key === 'status'" :color="record.held ? 'green' : 'red'">
              {{ record.held ? t('syncStatus.already') : t('detail.keyMissing') }}
            </a-tag>
          </template>
        </a-table>
        <span v-else-if="keyStatus" class="text-muted-foreground">{{
          nodeKeyStateText(keyStatus)
        }}</span>
      </section>
    </div>
  </a-drawer>
</template>
