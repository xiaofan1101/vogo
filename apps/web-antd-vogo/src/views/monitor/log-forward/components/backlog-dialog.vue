<script lang="ts" setup>
import type { LogForwardApi } from '#/api/monitor/log-forward';

import { computed, ref } from 'vue';

import { getLogForwardBacklogApi } from '#/api/monitor/log-forward';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { logTypeLabel } from '../options';

defineOptions({ name: 'LogForwardBacklogDialog' });

const props = defineProps<{ isPlatform: boolean }>();

const t = (key: string) => $t(`operations.logForward.${key}`);

const visible = ref(false);
const loading = ref(false);
const target = ref<LogForwardApi.Target>();
const items = ref<LogForwardApi.BacklogItem[]>([]);
let requestVersion = 0;

const backlogColumns = computed(() => [
  ...(props.isPlatform
    ? [{ dataIndex: 'tenantId', title: t('tenant'), width: LIST_WIDTH.id }]
    : []),
  { dataIndex: 'logType', title: t('logTypesLabel'), width: 180 },
  { dataIndex: 'count', title: t('backlogCount'), width: 140 },
]);

function countText(item: LogForwardApi.BacklogItem) {
  return item.capped ? `${item.count}+` : String(item.count);
}

async function load() {
  if (!target.value) return;
  const version = ++requestVersion;
  loading.value = true;
  try {
    const data = await getLogForwardBacklogApi(target.value.id);
    if (version === requestVersion) items.value = data.items;
  } finally {
    if (version === requestVersion) loading.value = false;
  }
}

function openDialog(record: LogForwardApi.Target) {
  target.value = record;
  items.value = [];
  visible.value = true;
  void load();
}

defineExpose({ open: openDialog });
</script>

<template>
  <a-modal
    v-model:open="visible"
    :footer="null"
    :title="target ? `${t('backlogTitle')} - ${target.name}` : t('backlogTitle')"
    :width="640"
  >
    <p class="mb-3 text-sm text-muted-foreground">{{ t('backlogHint') }}</p>
    <a-table
      :columns="backlogColumns"
      :data-source="items"
      :loading="loading"
      :locale="{ emptyText: t('backlogEmpty') }"
      :pagination="false"
      :row-key="(item: LogForwardApi.BacklogItem) => `${item.tenantId}:${item.logType}`"
      :scroll="{ x: 'max-content', y: 360 }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'logType'">
          {{ logTypeLabel(record.logType) }}
        </template>
        <template v-else-if="column.dataIndex === 'count'">
          {{ countText(record as LogForwardApi.BacklogItem) }}
        </template>
      </template>
    </a-table>
    <div class="mt-3 text-end">
      <a-button :loading="loading" @click="load">{{ $t('common.refresh') }}</a-button>
    </div>
  </a-modal>
</template>
