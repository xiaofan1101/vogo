<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { getServerInfoApi, type ServerApi } from '#/api/monitor/server';

defineOptions({ name: 'ServerMonitor' });

const loading = ref(false);
const serverInfo = ref<ServerApi.ServerInfo>();
const autoRefresh = ref(false);
let timer: ReturnType<typeof setInterval> | undefined;

const diskPercent = computed(() => {
  const disk = serverInfo.value?.disk;
  return disk?.available && disk.total > 0
    ? Number(((disk.used / disk.total) * 100).toFixed(1))
    : 0;
});

function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86_400);
  const hours = Math.floor((seconds % 86_400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  return [days && `${days}天`, hours && `${hours}小时`, `${minutes}分钟`].filter(Boolean).join('');
}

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
    serverInfo.value = await getServerInfoApi();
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
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold">服务监控</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ serverInfo?.os.hostname || '-' }}</p>
      </div>
      <a-space>
        <a-tooltip title="刷新">
          <a-button :loading="loading" shape="circle" @click="loadData">
            <IconifyIcon icon="lucide:refresh-cw" />
          </a-button>
        </a-tooltip>
        <a-tooltip :title="autoRefresh ? '停止自动刷新' : '每 5 秒自动刷新'">
          <a-button
            :type="autoRefresh ? 'primary' : 'default'"
            shape="circle"
            @click="toggleAutoRefresh"
          >
            <IconifyIcon :icon="autoRefresh ? 'lucide:pause' : 'lucide:play'" />
          </a-button>
        </a-tooltip>
      </a-space>
    </div>

    <a-spin :spinning="loading">
      <a-row :gutter="[16, 16]">
        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="CPU">
            <a-progress
              :percent="Number((serverInfo?.cpu.usagePercent || 0).toFixed(1))"
              :status="serverInfo?.cpu.available ? 'normal' : 'exception'"
            />
            <a-descriptions class="mt-3" :column="1" size="small">
              <a-descriptions-item label="进程用户态">
                {{ serverInfo?.cpu.userSeconds.toFixed(2) || '-' }} 秒
              </a-descriptions-item>
              <a-descriptions-item label="进程系统态">
                {{ serverInfo?.cpu.systemSeconds.toFixed(2) || '-' }} 秒
              </a-descriptions-item>
              <a-descriptions-item label="逻辑核心">
                {{ serverInfo?.runtime.cpuNum ?? '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="进程内存">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="当前分配">
                {{ formatBytes(serverInfo?.memory.alloc || 0) }}
              </a-descriptions-item>
              <a-descriptions-item label="累计分配">
                {{ formatBytes(serverInfo?.memory.totalAlloc || 0) }}
              </a-descriptions-item>
              <a-descriptions-item label="向系统申请">
                {{ formatBytes(serverInfo?.memory.sys || 0) }}
              </a-descriptions-item>
              <a-descriptions-item label="GC 次数">
                {{ serverInfo?.memory.numGC ?? '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="磁盘">
            <template v-if="serverInfo?.disk.available">
              <a-progress :percent="diskPercent" />
              <a-descriptions class="mt-3" :column="1" size="small">
                <a-descriptions-item label="总容量">
                  {{ formatBytes(serverInfo.disk.total) }}
                </a-descriptions-item>
                <a-descriptions-item label="已使用">
                  {{ formatBytes(serverInfo.disk.used) }}
                </a-descriptions-item>
                <a-descriptions-item label="可用">
                  {{ formatBytes(serverInfo.disk.free) }}
                </a-descriptions-item>
              </a-descriptions>
            </template>
            <a-empty v-else :description="serverInfo?.disk.message || '暂无数据'" />
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="运行环境">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="操作系统">
                {{ serverInfo?.os.os }} / {{ serverInfo?.os.arch }}
              </a-descriptions-item>
              <a-descriptions-item label="Go 版本">
                {{ serverInfo?.runtime.goVersion || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="Goroutine">
                {{ serverInfo?.runtime.goroutineNum ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="运行时间">
                {{ formatUptime(serverInfo?.runtime.uptime || 0) }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="数据库连接池">
            <a-alert
              v-if="!serverInfo?.database.available"
              :message="serverInfo?.database.message || '数据库不可用'"
              show-icon
              type="error"
            />
            <a-descriptions v-else :column="2" bordered size="small">
              <a-descriptions-item label="打开">
                {{ serverInfo.database.openConnections }}
              </a-descriptions-item>
              <a-descriptions-item label="使用中">
                {{ serverInfo.database.inUse }}
              </a-descriptions-item>
              <a-descriptions-item label="空闲">{{ serverInfo.database.idle }}</a-descriptions-item>
              <a-descriptions-item label="上限">
                {{ serverInfo.database.maxOpen || '不限' }}
              </a-descriptions-item>
              <a-descriptions-item label="等待次数">
                {{ serverInfo.database.waitCount }}
              </a-descriptions-item>
              <a-descriptions-item label="等待耗时">
                {{ serverInfo.database.waitDurationMs }} ms
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :xs="24" :md="12" :xl="8">
          <a-card title="依赖与网络">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="Redis">
                <a-tag :color="serverInfo?.redis.available ? 'green' : 'red'">
                  {{
                    serverInfo?.redis.available
                      ? `${serverInfo.redis.latencyMs} ms`
                      : serverInfo?.redis.message || '不可用'
                  }}
                </a-tag>
              </a-descriptions-item>
              <a-descriptions-item label="接收流量">
                {{
                  serverInfo?.network.available
                    ? formatBytes(serverInfo.network.receivedBytes)
                    : serverInfo?.network.message || '不可用'
                }}
              </a-descriptions-item>
              <a-descriptions-item label="发送流量">
                {{
                  serverInfo?.network.available
                    ? formatBytes(serverInfo.network.sentBytes)
                    : serverInfo?.network.message || '不可用'
                }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :span="24">
          <a-card :title="`慢请求（≥ ${serverInfo?.slowRequests.thresholdMs || 0} ms）`">
            <template #extra>共 {{ serverInfo?.slowRequests.count || 0 }} 条</template>
            <a-table
              :columns="[
                { title: '方法', dataIndex: 'method', width: 90 },
                { title: '接口', dataIndex: 'url' },
                { title: '状态', dataIndex: 'status', width: 90 },
                { title: '耗时(ms)', dataIndex: 'duration', width: 110 },
                { title: '用户', dataIndex: 'username', width: 130 },
                { title: '时间', dataIndex: 'createdAt', width: 190 },
              ]"
              :data-source="serverInfo?.slowRequests.items || []"
              :pagination="false"
              row-key="createdAt"
              size="small"
            />
          </a-card>
        </a-col>
      </a-row>
    </a-spin>
  </div>
</template>
