<script lang="ts" setup>
import { onMounted, onUnmounted, ref } from "vue";

import { getServerInfoApi, type ServerApi } from "#/api/monitor/server";

defineOptions({ name: "ServerMonitor" });

const loading = ref(false);
const serverInfo = ref<ServerApi.ServerInfo>();
let timer: ReturnType<typeof setInterval> | null = null;
const autoRefresh = ref(false);

/** 格式化运行时间 */
function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const parts: string[] = [];
  if (days > 0) parts.push(`${days}天`);
  if (hours > 0) parts.push(`${hours}小时`);
  parts.push(`${minutes}分钟`);
  return parts.join("");
}

/** 格式化内存大小（字节转MB） */
function formatMemory(bytes: number): string {
  return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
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
  if (autoRefresh.value) {
    timer = setInterval(loadData, 5000);
  } else if (timer) {
    clearInterval(timer);
    timer = null;
  }
}

onMounted(() => {
  loadData();
});

onUnmounted(() => {
  if (timer) {
    clearInterval(timer);
  }
});
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <span class="text-lg font-medium">服务监控</span>
      <a-space>
        <a-button @click="loadData">刷新</a-button>
        <a-button :type="autoRefresh ? 'primary' : 'default'" @click="toggleAutoRefresh">
          {{ autoRefresh ? '停止自动刷新' : '自动刷新' }}
        </a-button>
      </a-space>
    </div>

    <a-spin :spinning="loading">
      <a-row :gutter="16">
        <a-col :span="8">
          <a-card title="操作系统信息">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="主机名">
                {{ serverInfo?.os?.hostname ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="操作系统">
                {{ serverInfo?.os?.os ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="系统架构">
                {{ serverInfo?.os?.arch ?? '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :span="8">
          <a-card title="运行时信息">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="Go版本">
                {{ serverInfo?.runtime?.goVersion ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="Goroutine数">
                {{ serverInfo?.runtime?.goroutineNum ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="CPU核数">
                {{ serverInfo?.runtime?.cpuNum ?? '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="运行时间">
                {{ serverInfo?.runtime?.uptime ? formatUptime(serverInfo.runtime.uptime) : '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>

        <a-col :span="8">
          <a-card title="内存信息">
            <a-descriptions :column="1" bordered size="small">
              <a-descriptions-item label="当前分配">
                {{ serverInfo?.memory?.alloc ? formatMemory(serverInfo.memory.alloc) : '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="累计分配">
                {{ serverInfo?.memory?.totalAlloc ? formatMemory(serverInfo.memory.totalAlloc) : '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="系统内存">
                {{ serverInfo?.memory?.sys ? formatMemory(serverInfo.memory.sys) : '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="GC次数">
                {{ serverInfo?.memory?.numGC ?? '-' }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>
      </a-row>
    </a-spin>
  </div>
</template>
