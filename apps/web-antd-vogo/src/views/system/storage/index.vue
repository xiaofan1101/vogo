<script lang="ts" setup>
import { onMounted, ref } from 'vue';

import { getSystemStorageApi, type SystemStatusApi } from '#/api/system/status';

defineOptions({ name: 'SystemStorage' });

const loading = ref(false);
const storage = ref<SystemStatusApi.StorageInfo>();

function formatSize(size: number) {
  if (size >= 1024 * 1024 * 1024) return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`;
  if (size >= 1024 * 1024) return `${(size / 1024 / 1024).toFixed(2)} MB`;
  if (size >= 1024) return `${(size / 1024).toFixed(2)} KB`;
  return `${size} B`;
}

async function loadData() {
  loading.value = true;
  try {
    storage.value = await getSystemStorageApi();
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <span class="text-lg font-medium">{{ $t('system.texts.storageStatus') }}</span>
      <a-button @click="loadData">{{ $t('system.texts.refresh') }}</a-button>
    </div>
    <a-spin :spinning="loading">
      <a-card>
        <a-descriptions bordered :column="1">
          <a-descriptions-item :label="$t('system.texts.storageDriver')">
            {{ storage?.driver ?? '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('system.texts.fileCount')">
            {{ storage?.fileCount ?? 0 }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('system.texts.storageUsed')">
            {{ formatSize(storage?.totalSize ?? 0) }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('system.texts.publicPath')">
            {{ storage?.publicPrefix ?? '-' }}
          </a-descriptions-item>
        </a-descriptions>
      </a-card>
    </a-spin>
  </div>
</template>
