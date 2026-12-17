<script lang="ts" setup>
import type { MonitorOperationsApi } from '#/api/monitor/operations';
import type { ServerApi } from '#/api/monitor/server';

import { computed, onMounted, onUnmounted, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { getHostTrendApi } from '#/api/monitor/operations';
import { getServerInfoApi } from '#/api/monitor/server';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'ServerMonitor' });

// 构建时间是 UTC 的 RFC 3339；开发构建未注入时后端返回 dev，原样显示。
const UNINJECTED_BUILD_TIME = 'dev';

const loading = ref(false);
const serverInfo = ref<ServerApi.ServerInfo>();
const hostTrend = ref<MonitorOperationsApi.HostTrendItem[]>([]);
const autoRefresh = ref(false);
let timer: ReturnType<typeof setInterval> | undefined;

const diskPercent = computed(() => {
  const disk = serverInfo.value?.disk;
  return disk?.available && disk.total > 0
    ? Number(((disk.used / disk.total) * 100).toFixed(1))
    : 0;
});

function formatBuildTime(value?: string): string {
  if (!value) return '-';
  return value === UNINJECTED_BUILD_TIME ? value : formatDateTime(value);
}

function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86_400);
  const hours = Math.floor((seconds % 86_400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  return [
    days && $t('monitor.server.uptimeDays', { value: days }),
    hours && $t('monitor.server.uptimeHours', { value: hours }),
    $t('monitor.server.uptimeMinutes', { value: minutes }),
  ]
    .filter(Boolean)
    .join('');
}

const slowRequestColumns = computed(() => [
  { title: $t('monitor.server.requestMethod'), dataIndex: 'method', width: 90 },
  { title: $t('monitor.server.requestUrl'), dataIndex: 'url', width: 320 },
  { title: $t('monitor.server.requestDuration'), dataIndex: 'duration', width: 110 },
  { title: $t('monitor.server.requestUser'), dataIndex: 'username', width: LIST_WIDTH.username },
  { title: $t('monitor.common.status'), dataIndex: 'status', width: LIST_WIDTH.status },
  {
    customRender: renderDateTimeCell,
    title: $t('monitor.server.requestTime'),
    dataIndex: 'createdAt',
    width: LIST_WIDTH.dateTime,
  },
]);

const hostTrendColumns = computed(() => [
  {
    customRender: renderDateTimeCell,
    dataIndex: 'at',
    title: $t('operations.common.time'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'instanceId', title: $t('operations.monitor.instance'), width: 220 },
  { dataIndex: 'available', title: $t('operations.common.status'), width: 100 },
  { dataIndex: 'cpuPercent', title: 'CPU', width: 100 },
  { dataIndex: 'memoryPercent', title: $t('operations.monitor.memory'), width: 110 },
  { dataIndex: 'diskPercent', title: $t('operations.monitor.disk'), width: 110 },
  { dataIndex: 'processMemory', title: $t('operations.monitor.processMemory'), width: 140 },
  { dataIndex: 'databaseAvailable', title: $t('operations.monitor.database'), width: 110 },
  { dataIndex: 'redisAvailable', title: 'Redis', width: 100 },
]);

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '-';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  return `${value.toFixed(index === 0 ? 0 : 2)} ${units[index]}`;
}

async function loadData() {
  loading.value = true;
  try {
    const [info, trend] = await Promise.all([getServerInfoApi(), getHostTrendApi('24h')]);
    serverInfo.value = info;
    hostTrend.value = trend.items;
  } finally {
    loading.value = false;
  }
}

function toggleAutoRefresh() {
  autoRefresh.value = !autoRefresh.value;
  if (timer) {
    clearInterval(timer);
    timer = undefined;
  }
  if (autoRefresh.value) timer = setInterval(loadData, 5000);
}

onMounted(loadData);
onUnmounted(() => timer && clearInterval(timer));
</script>

<template>
  <BusinessDataView
    :description="serverInfo?.os.hostname || '-'"
    :title="$t('monitor.server.title')"
  >
    <template #extra>
      <a-button :loading="loading" @click="loadData">{{ $t('common.refresh') }}</a-button>
      <a-button :type="autoRefresh ? 'primary' : 'default'" @click="toggleAutoRefresh">
        {{ autoRefresh ? $t('monitor.server.stopAutoRefresh') : $t('monitor.server.autoRefresh') }}
      </a-button>
    </template>
    <a-spin :spinning="loading">
      <a-row :gutter="[16, 16]">
        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="CPU">
            <a-progress
              :percent="Number((serverInfo?.cpu.usagePercent || 0).toFixed(1))"
              :status="serverInfo?.cpu.available ? 'normal' : 'exception'"
            />
            <a-descriptions class="mt-3" :column="1" size="small">
              <a-descriptions-item :label="$t('monitor.server.cpuUser')">
                {{ serverInfo?.cpu.userSeconds.toFixed(2) || '-' }}
                {{ $t('monitor.server.seconds') }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.cpuSystem')">
                {{ serverInfo?.cpu.systemSeconds.toFixed(2) || '-' }}
                {{ $t('monitor.server.seconds') }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.cpuCores')">
                {{ serverInfo?.runtime.cpuNum ?? '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card :title="$t('monitor.server.memory')">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item :label="$t('monitor.server.currentAllocated')">
                {{ formatBytes(serverInfo?.memory.alloc || 0) }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.totalAllocated')">
                {{ formatBytes(serverInfo?.memory.totalAlloc || 0) }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.systemAllocated')">
                {{ formatBytes(serverInfo?.memory.sys || 0) }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.gcCount')">
                {{ serverInfo?.memory.numGC ?? '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card :title="$t('monitor.server.disk')">
            <template v-if="serverInfo?.disk.available">
              <a-progress :percent="diskPercent" />
              <a-descriptions class="mt-3" :column="1" size="small">
                <a-descriptions-item :label="$t('monitor.server.diskTotal')">
                  {{ formatBytes(serverInfo.disk.total) }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('monitor.server.diskUsed')">
                  {{ formatBytes(serverInfo.disk.used) }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('monitor.server.diskAvailable')">
                  {{ formatBytes(serverInfo.disk.free) }}
                </a-descriptions-item>
              </a-descriptions>
            </template>
            <a-empty v-else :description="serverInfo?.disk.message || $t('common.noData')" />
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card :title="$t('monitor.server.runtime')">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item :label="$t('monitor.server.version')">
                {{ serverInfo?.runtime.version || '-' }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.commit')">
                <span :title="serverInfo?.runtime.commit">
                  {{ serverInfo?.runtime.commit?.slice(0, 12) || '-' }}
                </span>
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.buildTime')">
                {{ formatBuildTime(serverInfo?.runtime.buildTime) }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.operatingSystem')">
                {{ serverInfo?.os.os }} / {{ serverInfo?.os.arch }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.goVersion')">
                {{ serverInfo?.runtime.goVersion || '-' }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.goroutine')">
                {{ serverInfo?.runtime.goroutineNum ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.uptime')">
                {{ formatUptime(serverInfo?.runtime.uptime || 0) }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card :title="$t('monitor.server.database')">
            <a-alert
              v-if="!serverInfo?.database.available"
              :message="serverInfo?.database.message || $t('monitor.server.databaseUnavailable')"
              show-icon
              type="error"
            />
            <a-descriptions v-else :column="2" bordered size="small">
              <a-descriptions-item :label="$t('monitor.server.open')">
                {{ serverInfo.database.openConnections }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.inUse')">
                {{ serverInfo.database.inUse }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.idle')">
                {{ serverInfo.database.idle }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.databaseLimit')">
                {{ serverInfo.database.maxOpen || $t('monitor.server.noLimit') }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.waitCount')">
                {{ serverInfo.database.waitCount }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.waitDuration')">
                {{ serverInfo.database.waitDurationMs }} ms
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card :title="$t('monitor.server.dependencies')">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="Redis">
                <a-tag :color="serverInfo?.redis.available ? 'green' : 'red'">
                  {{
                    serverInfo?.redis.available
                      ? `${serverInfo.redis.latencyMs} ms`
                      : serverInfo?.redis.message || $t('monitor.common.unavailable')
                  }}
                </a-tag>
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.networkReceived')">
                {{
                  serverInfo?.network.available
                    ? formatBytes(serverInfo.network.receivedBytes)
                    : serverInfo?.network.message || $t('monitor.common.unavailable')
                }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('monitor.server.networkSent')">
                {{
                  serverInfo?.network.available
                    ? formatBytes(serverInfo.network.sentBytes)
                    : serverInfo?.network.message || $t('monitor.common.unavailable')
                }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :span="24">
          <a-card :title="$t('operations.monitor.hostTrend')">
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="hostTrendColumns"
              :data-source="hostTrend"
              :pagination="false"
              row-key="at"
              size="small"
            >
              <template #bodyCell="{ column, record, text }">
                <template
                  v-if="
                    column.dataIndex === 'available' ||
                    column.dataIndex === 'databaseAvailable' ||
                    column.dataIndex === 'redisAvailable'
                  "
                >
                  <a-tag :color="text ? 'green' : 'red'">
                    {{
                      text ? $t('operations.common.available') : $t('operations.common.unavailable')
                    }}
                  </a-tag>
                </template>
                <template
                  v-else-if="
                    column.dataIndex === 'cpuPercent' ||
                    column.dataIndex === 'memoryPercent' ||
                    column.dataIndex === 'diskPercent'
                  "
                >
                  {{ Number(text).toFixed(1) }}%
                </template>
                <template v-else-if="column.dataIndex === 'processMemory'">
                  {{ formatBytes(record.processMemory) }}
                </template>
              </template>
            </a-table>
          </a-card>
        </a-col>

        <a-col :span="24">
          <a-card
            :title="
              $t('monitor.server.slowRequests', {
                threshold: serverInfo?.slowRequests.thresholdMs || 0,
              })
            "
          >
            <template #extra>
              {{
                $t('monitor.server.slowRequestCount', {
                  count: serverInfo?.slowRequests.count || 0,
                })
              }}
            </template>
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="slowRequestColumns"
              :data-source="serverInfo?.slowRequests.items || []"
              :pagination="false"
              row-key="createdAt"
              size="small"
            />
          </a-card>
        </a-col>
      </a-row>
    </a-spin>
  </BusinessDataView>
</template>
