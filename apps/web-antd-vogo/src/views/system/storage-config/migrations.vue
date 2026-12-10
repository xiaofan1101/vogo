<script lang="ts" setup>
import type { StorageConfigApi } from '#/api/system/storage-config';

import { computed, onBeforeUnmount, onMounted, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { Modal } from 'ant-design-vue';

import { getStorageMigrationsApi, stopStorageMigrationApi } from '#/api/system/storage-config';
import { $t } from '#/locales';

import { migrationPercent } from './storage-migration';

defineOptions({ name: 'StorageMigrations' });

const props = defineProps<{ configs: StorageConfigApi.Item[] }>();
const emit = defineEmits<{ finished: [] }>();

// 迁移由后台每 10 秒处理一批，进行中时按相近频率刷新进度。
const POLL_INTERVAL_MS = 5000;
const items = ref<StorageConfigApi.Migration[]>([]);
const running = computed(() => items.value.some((item) => item.status === 'running'));
let timer: ReturnType<typeof setTimeout> | undefined;
let disposed = false;

function configName(id: string) {
  return props.configs.find((item) => item.id === id)?.name ?? id;
}

function progressStatus(item: StorageConfigApi.Migration) {
  if (item.status === 'running') return 'active';
  return item.status === 'stopped' || item.failedCount > 0 ? 'exception' : 'success';
}

async function reload() {
  if (timer) clearTimeout(timer);
  const wasRunning = running.value;
  try {
    const result = await getStorageMigrationsApi();
    items.value = result.items;
  } finally {
    // 请求失败时保留上次进度并继续轮询；页面离开后不再续约。
    if (!disposed) {
      if (wasRunning && !running.value) emit('finished');
      if (running.value) timer = setTimeout(reload, POLL_INTERVAL_MS);
    }
  }
}

function stop(item: StorageConfigApi.Migration) {
  Modal.confirm({
    content: $t('system.texts.stopMigrationConfirm'),
    okButtonProps: { danger: true },
    title: $t('system.texts.stopMigration'),
    async onOk() {
      await stopStorageMigrationApi(item.id);
      await reload();
    },
  });
}

onMounted(reload);
onBeforeUnmount(() => {
  disposed = true;
  if (timer) clearTimeout(timer);
});
defineExpose({ reload });
</script>

<template>
  <div v-if="items.length > 0" class="mt-6">
    <h2 class="mb-2 text-base font-medium">{{ $t('system.texts.storageMigrations') }}</h2>
    <p class="text-muted-foreground mb-3 text-sm">{{ $t('system.texts.storageMigrationHint') }}</p>
    <a-list :data-source="items" bordered size="small">
      <template #renderItem="{ item }">
        <a-list-item>
          <div class="w-full">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span>
                {{
                  $t('system.texts.migrationFromArg0ToArg1', {
                    arg0: configName(item.sourceConfigId),
                    arg1: configName(item.targetConfigId),
                  })
                }}
              </span>
              <span class="flex items-center gap-2">
                <span class="text-muted-foreground text-xs">
                  {{ formatDateTime(item.finishedAt || item.createdAt) }}
                </span>
                <a-button
                  v-if="item.status === 'running'"
                  v-access:code="'system:storage-config:migrate'"
                  danger
                  size="small"
                  type="link"
                  @click="stop(item)"
                >
                  {{ $t('system.texts.stopMigration') }}
                </a-button>
              </span>
            </div>
            <a-progress :percent="migrationPercent(item)" :status="progressStatus(item)" />
            <div class="text-muted-foreground text-xs">
              {{
                $t('system.texts.migrationCountsArg0Arg1Arg2', {
                  arg0: item.migratedCount,
                  arg1: item.failedCount,
                  arg2: item.totalCount,
                })
              }}
              <span v-if="item.lastError" class="ml-2 text-red-500">{{ item.lastError }}</span>
            </div>
          </div>
        </a-list-item>
      </template>
    </a-list>
  </div>
</template>
